// Package config is factory/config.py: schema, validation and effective values
// (design 8.6, 13.8, 13.9). Unknown keys and values fail closed. While
// `enabled` is false, a required key may be null.
package config

import (
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/approvers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/dod"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envrules"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

// The files of a project, relative to its root.
const (
	Rel           = ".factory/config.json"
	AssessmentRel = ".factory/assessment.md"
	dodDirRel     = ".factory/dod"
)

// Problem is one finding, at a key path.
type Problem struct{ Path, Message string }

func (p Problem) String() string { return p.Path + ": " + p.Message }

// Report is the result of the offline checks.
type Report struct {
	Problems []Problem
	Nulls    []string
	Enabled  bool
}

// OK says whether the config passes.
func (r Report) OK() bool { return len(r.Problems) == 0 }

type ctx struct {
	enabled  bool
	problems []Problem
	nulls    []string
}

func (c *ctx) add(path, message string) { c.problems = append(c.problems, Problem{path, message}) }

// full is Python's re.fullmatch for the fixed patterns of the schema.
func full(expr string) *regexp.Regexp { return regexp.MustCompile(`\A(?:` + expr + `)\z`) }

var (
	envNameRE      = full(`[A-Za-z_][A-Za-z0-9_]*`)
	ownerRepoRE    = full(`[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)
	exactVersionRE = full(`[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?`)
	siteRE         = full(`https://[^` + pycompat.SpaceClass + `/]+(?:/[^` + pycompat.SpaceClass + `]*)?`)
	fieldNameRE    = full(`[A-Za-z0-9][A-Za-z0-9 _.-]{0,59}`)
	youtrackIDRE   = full(`[0-9]{1,20}-[0-9]{1,20}`)
	branchRE       = full(`[A-Za-z0-9._/-]+`)
	labelPrefixRE  = full(`[a-z0-9:_-]+`)
	dateRE         = full(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	dodFileRE      = full(`\.factory/dod/[^/]+`)
	headingRE      = full(`[^\n#]+`)
	harnessNameRE  = full(`[a-z0-9-]+`)
	flagRE         = full(`-[^` + pycompat.SpaceClass + `]+`)
	accountRE      = full(`[A-Za-z0-9._:@-]+`)
	hostUserRE     = full(`[0-9]+`)
	shellRE        = full(`shell\((prefix:)?(.+)\)`)
	programRE      = full(`[A-Za-z0-9][A-Za-z0-9._+-]*`)
)

func isPosInt(v any) bool {
	n, ok := v.(*big.Int)
	return ok && n.Sign() > 0
}

func join(base, key string) string {
	if base == "" {
		return key
	}
	return base + "." + key
}

// spec maps a key to "is it required".
type spec map[string]bool

// object checks known keys only and required keys present.
func (c *ctx) object(path string, value any, allowed spec) *strictjson.Object {
	obj := object(value)
	if obj == nil {
		where := path
		if where == "" {
			where = "(root)"
		}
		c.add(where, "must be an object")
		return nil
	}
	for _, key := range obj.Keys {
		if _, ok := allowed[key]; !ok {
			c.add(join(path, key), "unknown key")
		}
	}
	for key, required := range allowed {
		if required && !obj.Has(key) {
			c.add(join(path, key), "required key is missing")
		}
	}
	return obj
}

// present handles absent keys and nulls. It says whether to check the value.
func (c *ctx) present(obj *strictjson.Object, path, key string, required bool) (any, bool) {
	value, ok := obj.Get(key)
	if !ok {
		return nil, false
	}
	if value == nil {
		where := join(path, key)
		if required {
			c.nulls = append(c.nulls, where)
			if c.enabled {
				c.add(where, "is null, but `enabled` is true")
			}
		} else {
			c.add(where, "may not be null")
		}
		return nil, false
	}
	return value, true
}

func (c *ctx) str(path string, v any, re *regexp.Regexp, what string) bool {
	s, ok := v.(string)
	if !ok || s == "" {
		c.add(path, "must be a non-empty string")
		return false
	}
	if re != nil && !re.MatchString(s) {
		if what == "" {
			what = "well-formed"
		}
		c.add(path, "must be "+what)
		return false
	}
	return true
}

func (c *ctx) anyStr(path string, v any) bool { return c.str(path, v, nil, "") }

func (c *ctx) boolean(path string, v any) bool {
	if _, ok := v.(bool); !ok {
		c.add(path, "must be true or false")
		return false
	}
	return true
}

func (c *ctx) posInt(path string, v any) {
	if !isPosInt(v) {
		c.add(path, "must be a whole number of 1 or more")
	}
}

func (c *ctx) enum(path string, v any, values []string) bool {
	if !shipped.Has(values, v) {
		c.add(path, "must be one of "+strings.Join(values, ", "))
		return false
	}
	return true
}

// regex checks a config regex. groups < 0 means any number.
func (c *ctx) regex(path string, v any, groups int) bool {
	s, ok := v.(string)
	if !ok || s == "" {
		c.add(path, "must be a non-empty regex string")
		return false
	}
	rx, why := pattern.Compile(s, true)
	if rx == nil {
		c.add(path, why)
		return false
	}
	if groups >= 0 && rx.Groups != groups {
		c.add(path, "regex must have exactly "+strconv.Itoa(groups)+" capture group(s), has "+strconv.Itoa(rx.Groups))
		return false
	}
	return true
}

func (c *ctx) anyRegex(path string, v any) bool { return c.regex(path, v, -1) }

func (c *ctx) list(path string, v any, nonEmpty bool, item func(string, any) bool) bool {
	list, ok := v.([]any)
	if !ok {
		c.add(path, "must be a list")
		return false
	}
	if nonEmpty && len(list) == 0 {
		c.add(path, "must not be empty")
		return false
	}
	all := true
	for i, entry := range list {
		all = item(path+"["+strconv.Itoa(i)+"]", entry) && all
	}
	return all
}

func (c *ctx) strMap(path string, v any, keyRE *regexp.Regexp, keyWhat string, valueRE *regexp.Regexp, valueWhat string) bool {
	obj := object(v)
	if obj == nil {
		c.add(path, "must be an object")
		return false
	}
	all := true
	for _, key := range obj.Keys {
		if !keyRE.MatchString(key) {
			c.add(join(path, key), "key must be "+keyWhat)
			all = false
		}
		s, isStr := obj.Value(key).(string)
		if !isStr {
			c.add(join(path, key), "value must be a string")
			all = false
		} else if valueRE != nil && !valueRE.MatchString(s) {
			c.add(join(path, key), "value must be "+valueWhat)
			all = false
		}
	}
	return all
}

func (c *ctx) approver(path string, v any) bool {
	if _, err := approvers.Parse(v); err != nil {
		c.add(path, err.Error())
		return false
	}
	return true
}

func (c *ctx) file(path string, v any) bool {
	if s, ok := v.(string); !ok || !pattern.IsSafeRelative(s) {
		c.add(path, "must be a relative file name with no `..`")
		return false
	}
	return true
}

func distinct(v []any) bool { return len(unique(v)) == len(v) }

func (c *ctx) tracker(cfg *strictjson.Object, testEnabled bool) {
	obj := c.object("tracker", cfg.Value("tracker"), spec{
		"type": true, "site": false, "repo": false, "bot_account_id": true, "states": true,
		"gate1_actors": true, "comment_authors": false, "reporters": false, "state_field": false,
	})
	if obj == nil {
		return
	}
	ttype := ""
	if v, ok := c.present(obj, "tracker", "type", true); ok && c.enum("tracker.type", v, shipped.TrackerTypes) {
		ttype = v.(string)
	}

	// site for Jira and YouTrack, repo for GitHub Issues.
	switch ttype {
	case "github-issues":
		if obj.Has("site") {
			c.add("tracker.site", "not used by github-issues; set tracker.repo")
		}
		if !obj.Has("repo") {
			c.add("tracker.repo", "required key is missing")
		}
		if v, ok := c.present(obj, "tracker", "repo", true); ok {
			c.str("tracker.repo", v, ownerRepoRE, "`owner/repo`")
		}
	case "jira-cloud", "youtrack":
		if obj.Has("repo") {
			c.add("tracker.repo", "not used by "+ttype+"; set tracker.site")
		}
		if !obj.Has("site") {
			c.add("tracker.site", "required key is missing")
		}
		if v, ok := c.present(obj, "tracker", "site", true); ok {
			c.str("tracker.site", v, siteRE, "an https:// URL")
		}
	}

	if v, ok := c.present(obj, "tracker", "state_field", false); ok {
		if ttype != "youtrack" {
			c.add("tracker.state_field", "only youtrack keeps the factory state in a field of its own")
		} else {
			c.str("tracker.state_field", v, fieldNameRE, "a field name")
		}
	}

	if v, ok := c.present(obj, "tracker", "bot_account_id", true); ok {
		c.anyStr("tracker.bot_account_id", v)
		if s, isStr := v.(string); ttype == "youtrack" && isStr && !youtrackIDRE.MatchString(s) {
			c.add("tracker.bot_account_id", "a YouTrack user ID looks like 1-5")
		}
	}

	if v, ok := c.present(obj, "tracker", "gate1_actors", true); ok {
		c.approver("tracker.gate1_actors", v)
	}

	if v, ok := c.present(obj, "tracker", "comment_authors", false); ok {
		author := func(p string, e any) bool {
			if s, isStr := e.(string); isStr && strings.HasPrefix(s, "group:") {
				return c.approver(p, e)
			}
			return c.enum(p, e, shipped.CommentAuthorNames)
		}
		if c.list("tracker.comment_authors", v, true, author) && !distinct(v.([]any)) {
			c.add("tracker.comment_authors", "lists an entry twice")
		}
	}

	if v, ok := c.present(obj, "tracker", "reporters", false); ok && v != "gate1_actors" {
		c.approver("tracker.reporters", v)
	}

	if v, ok := c.present(obj, "tracker", "states", true); ok {
		c.states(v, ttype, testEnabled)
	}
}

func (c *ctx) states(v any, ttype string, testEnabled bool) {
	const path = "tracker.states"
	states := object(v)
	if states == nil {
		c.add(path, "must be an object")
		return
	}
	// GitHub labels and the YouTrack factory field: no value means backlog or done.
	var unmapped []string
	if ttype == "github-issues" || ttype == "youtrack" {
		unmapped = shipped.GitHubUnmappedStates
	}
	for _, key := range states.Keys {
		if !slices.Contains(shipped.States, key) {
			c.add(join(path, key), "unknown state")
		} else if slices.Contains(unmapped, key) {
			c.add(join(path, key), ttype+" does not map this state: an empty value means "+key)
		}
	}
	for _, key := range shipped.States {
		if slices.Contains(unmapped, key) || (key == "test" && !testEnabled) {
			continue
		}
		if !states.Has(key) {
			c.add(join(path, key), "state is not mapped")
		}
	}
	seen := map[string]string{}
	for _, key := range states.Keys {
		value := states.Value(key)
		if value == nil {
			c.nulls = append(c.nulls, join(path, key))
			if c.enabled {
				c.add(join(path, key), "is null, but `enabled` is true")
			}
			continue
		}
		s, ok := value.(string)
		if !ok || s == "" {
			c.add(join(path, key), "must be a non-empty string")
			continue
		}
		folded := pycompat.Casefold(s)
		if first, taken := seen[folded]; taken {
			c.add(join(path, key), "shares its status or label with `"+first+"`")
		} else {
			seen[folded] = key
		}
	}
}

// youtrackIdentities: YouTrack accounts are not GitHub accounts, so GitHub
// teams (`group:`) and CODEOWNERS logins are refused.
func (c *ctx) youtrackIdentities(cfg *strictjson.Object) {
	tracker := object(cfg.Value("tracker"))
	if tracker.Value("type") != "youtrack" {
		return
	}
	authors := tracker.Value("comment_authors")
	switch authors.(type) {
	case []any, string, *strictjson.Object:
	default: // a number or bool: the type check reports it
		authors = []any{}
	}
	if truthy(authors) && contains(authors, "codeowners") {
		c.add("tracker.comment_authors", "codeowners names GitHub logins; not usable with youtrack")
	}
	gates := object(cfg.Value("gates"))
	specs := map[string]any{
		"tracker.gate1_actors": tracker.Value("gate1_actors"), "tracker.reporters": tracker.Value("reporters"),
	}
	for _, k := range []string{"intent_approvers", "spec_approvers", "plan_approvers"} {
		specs["gates."+k] = gates.Value(k)
	}
	for i, e := range iterate(authors) {
		specs["tracker.comment_authors["+strconv.Itoa(i)+"]"] = e
	}
	for path, v := range specs {
		if s, ok := v.(string); ok && strings.HasPrefix(s, "group:") {
			c.add(path, "group: names a GitHub team; use users: with YouTrack user IDs")
		}
	}
}

func (c *ctx) gitHost(cfg *strictjson.Object) {
	obj := c.object("git_host", cfg.Value("git_host"), spec{
		"type": true, "repo": true, "default_branch": false, "status_context": false,
	})
	if obj == nil {
		return
	}
	if v, ok := c.present(obj, "git_host", "type", true); ok {
		c.enum("git_host.type", v, shipped.HostTypes)
	}
	if v, ok := c.present(obj, "git_host", "repo", true); ok {
		c.str("git_host.repo", v, ownerRepoRE, "`owner/repo`")
	}
	if v, ok := c.present(obj, "git_host", "default_branch", false); ok {
		c.str("git_host.default_branch", v, branchRE, "a branch name")
	}
	if v, ok := c.present(obj, "git_host", "status_context", false); ok {
		c.anyStr("git_host.status_context", v)
	}
}

func (c *ctx) harness(cfg *strictjson.Object) {
	obj := c.object("harness", cfg.Value("harness"), spec{
		"type": true, "version": true, "model": true, "project_config_allow": false,
	})
	if obj == nil {
		return
	}
	if v, ok := c.present(obj, "harness", "type", true); ok {
		c.enum("harness.type", v, shipped.HarnessTypes)
	}
	for _, key := range []string{"version", "model"} {
		if v, ok := c.present(obj, "harness", key, true); ok {
			c.anyStr("harness."+key, v)
		}
	}
	if v, ok := c.present(obj, "harness", "project_config_allow", false); ok {
		c.list("harness.project_config_allow", v, false, c.anyStr)
	}
}

// refusedPrefixProgram: a `shell(prefix:...)` entry may not name a program
// that runs others.
func refusedPrefixProgram(program string) bool {
	name := strings.ReplaceAll(program, "\\", "/")
	name = pycompat.Casefold(name[strings.LastIndex(name, "/")+1:])
	name = strings.TrimSuffix(name, ".exe")
	if name == "" || strings.Contains(name, "=") { // `VAR=x prog` changes the env
		return true
	}
	return slices.Contains(shipped.PrefixRefused, name) ||
		slices.ContainsFunc(shipped.PrefixRefusedStems, func(stem string) bool { return strings.HasPrefix(name, stem) })
}

// tool checks the factory allowlist syntax (9.1).
func (c *ctx) tool(path string, v any) bool {
	entry, ok := v.(string)
	if !ok {
		c.add(path, "must be a string")
		return false
	}
	if entry == "read" || entry == "edit" || entry == "write" {
		return true
	}
	m := shellRE.FindStringSubmatch(entry)
	if m == nil {
		c.add(path, "must be read, edit, write, shell(<exact argv>) or shell(prefix:<argv prefix>)")
		return false
	}
	prefix := m[1] != ""
	argv, err := pycompat.ShlexSplit(m[2])
	if err != nil {
		c.add(path, "cannot split argv: "+err.Error())
		return false
	}
	if len(argv) == 0 {
		c.add(path, "argv is empty")
		return false
	}
	for _, part := range argv {
		if strings.ContainsAny(strings.ReplaceAll(part, "{change}", ""), "{}") {
			c.add(path, "only the {change} placeholder is allowed")
			return false
		}
	}
	switch {
	case !programRE.MatchString(argv[0]):
		// A path such as ./gradlew or node_modules/.bin/x runs repo code (9.1).
		c.add(path, "the program must be a bare name found on PATH, not a path")
	case !slices.Contains(shipped.FrameworkPrograms, argv[0]) || refusedPrefixProgram(argv[0]):
		c.add(path, "shell entries must name a framework CLI ("+strings.Join(shipped.FrameworkPrograms, ", ")+")")
	case prefix && len(argv) < 2:
		c.add(path, "prefix entries need a fixed subcommand")
	default:
		return true
	}
	return false
}

func (c *ctx) prompt(path string, v any) bool {
	s, ok := v.(string)
	if !ok || s == "" {
		c.add(path, "must be a non-empty string")
		return false
	}
	fields, err := pycompat.FormatFields(s)
	if err != nil {
		c.add(path, "bad placeholder: "+err.Error())
		return false
	}
	for _, f := range fields {
		if !slices.Contains(shipped.PromptPlaceholders, f.Name) || f.Spec != "" || f.Conversion != "" {
			allowed := "{" + strings.Join(shipped.PromptPlaceholders, "}, {") + "}"
			c.add(path, "unknown placeholder {"+f.Name+"}; allowed: "+allowed)
			return false
		}
	}
	return true
}

var blockFields = map[string]string{
	"version": "version", "spec_change_re": "regex1", "doc_paths": "regexes", "spec_files": "regexes",
	"plan_files": "regexes", "spec_required": "files", "plan_required": "files",
	"spec_main": "file", "intent_skill": "optstr", "spec_skill": "optstr",
	"plan_skill": "optstr", "test_skill": "optstr", "intent_file": "file", "test_file": "file",
	"spec_prompts": "prompts", "plan_prompts": "prompts", "build_prompts": "prompts",
	"revise_prompt": "optprompt", "plan_tools": "tools", "build_tools": "tools",
	"build_writable_spec": "str", "env": "env", "forbidden_env": "env",
}

func (c *ctx) blockField(path, kind string, v any) {
	switch kind {
	case "version": // null means "not pinned yet"; floating versions fail
		if v != nil {
			c.str(path, v, exactVersionRE, "an exact version such as 1.2.3")
		}
	case "regex1":
		c.regex(path, v, 1)
	case "regexes":
		c.list(path, v, false, c.anyRegex)
	case "files":
		c.list(path, v, false, c.file)
	case "file":
		c.file(path, v)
	case "optstr":
		if v != nil {
			c.anyStr(path, v)
		}
	case "str":
		c.anyStr(path, v)
	case "prompts":
		c.list(path, v, false, c.prompt)
	case "optprompt":
		if v != nil {
			c.prompt(path, v)
		}
	case "tools":
		c.list(path, v, false, c.tool)
	case "env":
		c.strMap(path, v, envNameRE, "an environment variable name", nil, "")
	}
}

// frameworks returns the enabled framework names that passed the enum check.
func (c *ctx) frameworks(cfg *strictjson.Object) []string {
	allowed := spec{"enabled": true, "default": false, "label_prefix": false}
	for _, name := range shipped.Frameworks {
		allowed[name] = false
	}
	obj := c.object("frameworks", cfg.Value("frameworks"), allowed)
	if obj == nil {
		return nil
	}
	var enabled []string
	framework := func(p string, e any) bool { return c.enum(p, e, shipped.Frameworks) }
	if v, ok := c.present(obj, "frameworks", "enabled", true); ok && c.list("frameworks.enabled", v, true, framework) {
		names := unique(v.([]any))
		if len(names) != len(v.([]any)) {
			c.add("frameworks.enabled", "lists a framework twice")
		}
		for _, n := range names {
			enabled = append(enabled, n.(string))
		}
	}
	if v, ok := c.present(obj, "frameworks", "default", false); ok && c.enum("frameworks.default", v, shipped.Frameworks) &&
		len(enabled) > 0 && !shipped.Has(enabled, v) {
		c.add("frameworks.default", "must be one of frameworks.enabled")
	}
	if v, ok := c.present(obj, "frameworks", "label_prefix", false); ok {
		c.str("frameworks.label_prefix", v, labelPrefixRE, "lowercase letters, digits, `:`, `_` or `-`")
	}

	for _, name := range shipped.Frameworks {
		path := "frameworks." + name
		block := object(obj.Value(name))
		if obj.Value(name) != nil && block == nil {
			c.add(path, "must be an object")
			continue
		}
		if block == nil {
			block = strictjson.NewObject()
		}
		if block.Has("install") {
			c.add(path+".install", "cannot be set in config; the install argv comes from the core's table (13.9)")
		}
		for _, key := range block.Keys {
			if _, known := blockFields[key]; !known && key != "install" {
				c.add(join(path, key), "unknown key")
			}
		}
		shippedBlock := shipped.Block(name)
		on := slices.Contains(enabled, name)
		if on && shippedBlock == nil {
			for key := range blockFields {
				if !block.Has(key) {
					c.add(join(path, key), "required key is missing; no shipped block exists for this framework")
				}
			}
		}
		for _, key := range block.Keys {
			if kind, known := blockFields[key]; known {
				c.blockField(join(path, key), kind, block.Value(key))
			}
		}
		if on && (shippedBlock != nil || block.Has("version")) {
			version, ok := block.Get("version")
			if !ok {
				version = shippedBlock.Value("version")
			}
			if version == nil {
				c.nulls = append(c.nulls, path+".version")
				if c.enabled {
					c.add(path+".version", "no pinned version, but `enabled` is true")
				}
			}
		}
	}
	return enabled
}

// phases returns whether the test phase is on.
func (c *ctx) phases(cfg *strictjson.Object) bool {
	if !cfg.Has("phases") {
		return false
	}
	allowed := spec{}
	for _, p := range shipped.Phases {
		allowed[p] = false
	}
	obj := c.object("phases", cfg.Value("phases"), allowed)
	if obj == nil {
		return false
	}
	testEnabled := false
	for _, phase := range shipped.QuestionPhases {
		if !obj.Has(phase) {
			continue
		}
		path := "phases." + phase
		p := c.object(path, obj.Value(phase),
			spec{"eagerness": false, "max_rounds": false, "max_questions": false, "topics": false})
		if p == nil {
			continue
		}
		if v, ok := p.Get("eagerness"); ok {
			c.enum(path+".eagerness", v, shipped.Eagerness)
		}
		for _, key := range []string{"max_rounds", "max_questions"} {
			if v, ok := p.Get(key); ok {
				c.posInt(path+"."+key, v)
			}
		}
		if v, ok := p.Get("topics"); ok {
			c.list(path+".topics", v, false, c.anyStr)
		}
	}
	if obj.Has("test") {
		t := c.object("phases.test", obj.Value("test"), spec{"enabled": false})
		if v, ok := t.Get("enabled"); ok && c.boolean("phases.test.enabled", v) {
			testEnabled = v.(bool)
		}
	}
	return testEnabled
}

func (c *ctx) gates(cfg *strictjson.Object) {
	obj := c.object("gates", cfg.Value("gates"), spec{
		"four_eyes": false, "risk_acceptance": false, "intent_approvers": false,
		"spec_approvers": true, "plan_approvers": true,
		"readiness_check": false, "readiness_file": false,
	})
	if obj == nil {
		return
	}
	fourEyes := true
	if v, ok := c.present(obj, "gates", "four_eyes", false); ok && c.boolean("gates.four_eyes", v) {
		fourEyes = v.(bool)
	}
	if !fourEyes && !obj.Has("risk_acceptance") {
		c.add("gates.risk_acceptance", "required when gates.four_eyes is false")
	}
	if obj.Has("risk_acceptance") {
		ra := c.object("gates.risk_acceptance", obj.Value("risk_acceptance"),
			spec{"who": true, "date": true, "reason": true})
		if v, ok := ra.Get("who"); ok {
			c.anyStr("gates.risk_acceptance.who", v)
		}
		if v, ok := ra.Get("date"); ok {
			c.str("gates.risk_acceptance.date", v, dateRE, "a date YYYY-MM-DD")
		}
		if v, ok := ra.Get("reason"); ok {
			c.anyStr("gates.risk_acceptance.reason", v)
		}
	}
	for _, key := range []string{"intent_approvers", "spec_approvers", "plan_approvers"} {
		if v, ok := c.present(obj, "gates", key, key != "intent_approvers"); ok {
			c.approver("gates."+key, v)
		}
	}
	if v, ok := c.present(obj, "gates", "readiness_check", false); ok {
		c.boolean("gates.readiness_check", v)
	}
	if v, ok := c.present(obj, "gates", "readiness_file", false); ok &&
		c.str("gates.readiness_file", v, dodFileRE, "a file under `.factory/dod/`") {
		c.file("gates.readiness_file", v)
	}
}

func (c *ctx) simpleSections(cfg *strictjson.Object) {
	if cfg.Has("debug") {
		d := c.object("debug", cfg.Value("debug"), spec{"trace": false})
		if v, ok := d.Get("trace"); ok {
			c.boolean("debug.trace", v)
		}
	}
	if cfg.Has("intake") {
		d := c.object("intake", cfg.Value("intake"), spec{"intent_heading": false, "spec_heading": false})
		if d != nil {
			for _, key := range []string{"intent_heading", "spec_heading"} {
				if v, ok := d.Get(key); ok {
					c.str("intake."+key, v, headingRE, "one line with no `#`")
				}
			}
			if h := d.Value("intent_heading"); h != nil && equal(h, d.Value("spec_heading")) {
				c.add("intake.spec_heading", "must differ from intake.intent_heading")
			}
		}
	}
	if cfg.Has("artifacts") {
		d := c.object("artifacts", cfg.Value("artifacts"),
			spec{"tag": false, "attach": false, "post_merge_links": false})
		if v, ok := d.Get("tag"); ok {
			c.boolean("artifacts.tag", v)
		}
		if v, ok := d.Get("attach"); ok {
			c.enum("artifacts.attach", v, shipped.AttachModes)
		}
		if v, ok := d.Get("post_merge_links"); ok {
			c.boolean("artifacts.post_merge_links", v)
		}
	}
	if cfg.Has("caps") {
		allowed := spec{}
		for _, k := range shipped.CapDefaults.Keys {
			allowed[k] = false
		}
		d := c.object("caps", cfg.Value("caps"), allowed)
		if d != nil {
			for _, key := range d.Keys {
				if shipped.CapDefaults.Has(key) {
					c.posInt("caps."+key, d.Value(key))
				}
			}
		}
	}
}

func (c *ctx) lists(cfg *strictjson.Object) {
	if v, ok := c.present(cfg, "", "build_paths", true); ok {
		c.list("build_paths", v, true, c.anyRegex)
	}
	if v, ok := c.present(cfg, "", "protected_paths", false); ok {
		c.list("protected_paths", v, false, c.anyRegex)
	}
	if v, ok := c.present(cfg, "", "test_command", true); ok && c.anyStr("test_command", v) {
		argv, err := pycompat.ShlexSplit(v.(string))
		if err != nil {
			c.add("test_command", "cannot split with shlex: "+err.Error())
		} else if len(argv) == 0 {
			c.add("test_command", "splits into an empty argv")
		}
	}
	if v, ok := c.present(cfg, "", "forbidden_flags", false); ok {
		if flags := object(v); flags == nil {
			c.add("forbidden_flags", "must be an object")
		} else {
			flag := func(p string, e any) bool { return c.str(p, e, flagRE, "a flag starting with `-`") }
			for _, name := range flags.Keys {
				path := join("forbidden_flags", name)
				if !harnessNameRE.MatchString(name) {
					c.add(path, "key must be a harness name")
				}
				c.list(path, flags.Value(name), false, flag)
			}
		}
	}
	if v, ok := c.present(cfg, "", "forbidden_env", false); ok {
		c.strMap("forbidden_env", v, envNameRE, "an environment variable name", nil, "")
		env := object(v)
		if env == nil {
			return
		}
		for _, name := range env.Keys {
			if value, isStr := env.Value(name).(string); isStr {
				if why := envrules.Forbidden(name, value, shipped.Frameworks); why != "" {
					c.add(join("forbidden_env", name), why)
				}
			}
		}
	}
}

var mergedBlockMaps = []string{"env", "forbidden_env"}

// mergedBlock is the shipped block, overridden field by field by the file
// block. `env` and `forbidden_env` merge: the file adds, shipped entries stay.
func mergedBlock(name string, fileBlock any) *strictjson.Object {
	block := strictjson.NewObject()
	if s := shipped.Block(name); s != nil {
		block = strictjson.Copy(s).(*strictjson.Object)
	}
	file := object(fileBlock)
	if file == nil {
		return block
	}
	for _, key := range file.Keys {
		value := file.Value(key)
		mine, theirs := object(value), object(block.Value(key))
		if slices.Contains(mergedBlockMaps, key) && mine != nil && theirs != nil {
			merged := strictjson.Copy(mine).(*strictjson.Object)
			for _, k := range theirs.Keys {
				merged.Set(k, theirs.Value(k)) // shipped entries win
			}
			block.Set(key, merged)
		} else {
			block.Set(key, strictjson.Copy(value))
		}
	}
	return block
}

func (c *ctx) shippedBlockMaps(fw *strictjson.Object, enabled []string) {
	for _, name := range enabled {
		file := object(fw.Value(name))
		if file == nil {
			continue
		}
		for _, key := range mergedBlockMaps {
			mine, theirs := object(file.Value(key)), object(shipped.Block(name).Value(key))
			if mine == nil || theirs == nil {
				continue
			}
			for _, v := range mine.Keys {
				if want, ok := theirs.Get(v); ok && !equal(want, mine.Value(v)) {
					c.add("frameworks."+name+"."+key+"."+v,
						"may not change the shipped value "+pycompat.Repr(want.(string)))
				}
			}
		}
	}
}

// envRules is check 8 of 13.9: shipped env rules stay; blocks add, never loosen.
func (c *ctx) envRules(cfg *strictjson.Object, enabled []string) {
	type rule struct{ value, source string }
	rules := map[string]rule{}
	for _, k := range shipped.ForbiddenEnv.Keys {
		rules[k] = rule{shipped.ForbiddenEnv.Value(k).(string), "shipped"}
	}
	addRules := func(source, path string, mapping any) {
		m := object(mapping)
		if m == nil {
			return
		}
		for _, name := range m.Keys {
			value, ok := m.Value(name).(string)
			if !ok {
				continue
			}
			have, known := rules[name]
			switch {
			case !known:
				rules[name] = rule{value, source}
			case have.value != value:
				c.add(join(path, name), "conflicts with the "+have.source+" rule "+name+"="+pycompat.Repr(have.value))
			}
		}
	}
	addRules("top-level", "forbidden_env", cfg.Value("forbidden_env"))
	fw := object(cfg.Value("frameworks"))
	c.shippedBlockMaps(fw, enabled)
	for _, name := range enabled {
		block := mergedBlock(name, fw.Value(name))
		addRules("frameworks."+name, "frameworks."+name+".forbidden_env", block.Value("forbidden_env"))
	}
	for _, name := range enabled {
		env := object(mergedBlock(name, fw.Value(name)).Value("env"))
		if env == nil {
			continue
		}
		for _, v := range env.Keys {
			path := "frameworks." + name + ".env." + v
			if why := envrules.Framework(name, v); why != "" {
				c.add(path, why)
				continue
			}
			if r, ok := rules[v]; ok {
				if r.value == "" {
					c.add(path, "sets a variable that a forbidden_env rule says must be unset")
				} else if env.Value(v) != r.value {
					c.add(path, "must equal "+pycompat.Repr(r.value)+" by a forbidden_env rule")
				}
			}
		}
	}
}

func program(path string) string { return pycompat.Casefold(path[strings.LastIndex(path, "/")+1:]) }

// toolsNotTestCommand: a shell entry never runs `test_command` (9.1).
func (c *ctx) toolsNotTestCommand(cfg *strictjson.Object, enabled []string) {
	command, ok := cfg.Value("test_command").(string)
	if !ok {
		return
	}
	test, err := pycompat.ShlexSplit(command)
	if err != nil {
		return
	}
	fw := object(cfg.Value("frameworks"))
	for _, name := range enabled {
		block := mergedBlock(name, fw.Value(name))
		for _, key := range []string{"plan_tools", "build_tools"} {
			entries, ok := block.Value(key).([]any)
			if !ok {
				continue
			}
			for i, e := range entries {
				entry, _ := e.(string)
				m := shellRE.FindStringSubmatch(entry)
				if m == nil {
					continue
				}
				argv, err := pycompat.ShlexSplit(m[2])
				if err != nil {
					continue
				}
				if len(argv) > 0 && len(test) > 0 && program(argv[0]) == program(test[0]) {
					c.add("frameworks."+name+"."+key+"["+strconv.Itoa(i)+"]",
						"uses the test_command program; only the test job runs it")
				}
			}
		}
	}
}

func (c *ctx) dodFiles(repo string) {
	for _, name := range shipped.DodFiles {
		label := dodDirRel + "/" + name
		path := filepath.Join(repo, label)
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			c.add(label, "definition-of-done file is missing (or not a regular file)")
			continue
		}
		text, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(text) {
			reason := "invalid UTF-8"
			if err != nil {
				reason = err.Error()
			}
			c.add(label, "cannot read as UTF-8: "+reason)
			continue
		}
		if _, err := dod.Parse(string(text)); err != nil {
			c.add(label, err.Error())
		}
	}
}

var topLevel = spec{
	"version": true, "init": false, "enabled": false, "key_pattern": true, "tracker": true,
	"identities": true, "git_host": true, "harness": true, "frameworks": true, "phases": false,
	"gates": true, "debug": false, "intake": false, "artifacts": false, "test_command": false,
	"build_paths": true, "protected_paths": false, "caps": false, "forbidden_flags": false,
	"forbidden_env": false,
}

// Validate runs the offline checks of 13.9. A repo enables the DoD file
// check. The error is a PyError: the config could not be checked.
func Validate(value any, repo string) (report Report, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(PyError)
			if !ok {
				e = PyError("RuntimeError") // a validator bug is still "invalid"
			}
			err = e
		}
	}()
	enabled := object(value).Value("enabled") == true
	c := &ctx{enabled: enabled}
	cfg := c.object("", value, topLevel)
	if cfg == nil {
		return Report{c.problems, nil, enabled}, nil
	}

	if v, ok := cfg.Get("version"); ok {
		if n, isInt := v.(*big.Int); !isInt || n.Cmp(big.NewInt(1)) != 0 {
			c.add("version", "must be 1")
		}
	}
	if v, ok := cfg.Get("enabled"); ok {
		if v == nil {
			c.add("enabled", "may not be null")
		} else {
			c.boolean("enabled", v)
		}
	}
	if cfg.Has("init") {
		init := c.object("init", cfg.Value("init"), spec{"completed_by": true})
		if v, ok := init.Get("completed_by"); ok {
			c.anyStr("init.completed_by", v)
		}
	}
	if v, ok := c.present(cfg, "", "key_pattern", true); ok && c.anyStr("key_pattern", v) {
		if rx, why := pattern.Compile(v.(string), false); rx == nil {
			c.add("key_pattern", why)
		}
	}
	if v, ok := c.present(cfg, "", "identities", true); ok &&
		c.strMap("identities", v, accountRE, "a tracker account ID", hostUserRE, "a numeric host user ID") {
		ids := object(v)
		var values []any
		for _, k := range ids.Keys {
			values = append(values, ids.Value(k))
		}
		if !distinct(values) {
			c.add("identities", "must be one-to-one; a host user ID appears twice")
		}
	}

	testEnabled := c.phases(cfg)
	c.youtrackIdentities(cfg)
	sections := []struct {
		key   string
		check func()
	}{
		{"tracker", func() { c.tracker(cfg, testEnabled) }},
		{"git_host", func() { c.gitHost(cfg) }},
		{"harness", func() { c.harness(cfg) }},
		{"gates", func() { c.gates(cfg) }},
	}
	for _, s := range sections {
		if _, ok := c.present(cfg, "", s.key, true); ok {
			s.check()
		}
	}
	var frameworks []string
	if _, ok := c.present(cfg, "", "frameworks", true); ok {
		frameworks = c.frameworks(cfg)
	}
	c.simpleSections(cfg)
	c.lists(cfg)
	c.envRules(cfg, frameworks)
	c.toolsNotTestCommand(cfg, frameworks)

	if enabled && !cfg.Has("init") {
		c.add("init", "the init block is missing, but `enabled` is true (13.8)")
	}
	if repo != "" {
		c.dodFiles(repo)
	}
	c.walkNulls(cfg)

	// Stable order: by path, then message.
	sort.Slice(c.problems, func(i, j int) bool {
		a, b := c.problems[i], c.problems[j]
		return a.Path < b.Path || (a.Path == b.Path && a.Message < b.Message)
	})
	sort.Strings(c.nulls)
	return Report{slices.Compact(c.problems), slices.Compact(c.nulls), enabled}, nil
}

// walkNulls is 13.8: once enabled, the file holds no null value anywhere.
func (c *ctx) walkNulls(cfg *strictjson.Object) {
	flagged := map[string]bool{}
	for _, p := range c.problems {
		flagged[p.Path] = true
	}
	var walk func(any, string)
	walk = func(value any, path string) {
		switch t := value.(type) {
		case nil:
			c.nulls = append(c.nulls, path)
			if c.enabled && !flagged[path] {
				c.add(path, "is null, but `enabled` is true; set a value or remove the key")
			}
		case *strictjson.Object:
			for _, k := range t.Keys {
				walk(t.Value(k), join(path, k))
			}
		case []any:
			for i, v := range t {
				walk(v, path+"["+strconv.Itoa(i)+"]")
			}
		}
	}
	walk(cfg, "")
}
