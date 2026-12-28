// Package check is factory/check.py, `factory check` (12.8): deterministic
// checks over `in/` and `out/`.
//
// No secrets, no network. Rows that need live state run in guard and publish.
// Publish re-runs every row here. Evaluate returns every failure, not just the
// first.
package check

import (
	"bytes"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/claudecode"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/patch"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

type object = strictjson.Object

// Inputs is what the rows read. Cfg is the effective config. Guard, Ticket and
// Comments passed their schema checks. Result and Harness are the parsed files
// of `out/`, as Optional reads them.
type Inputs struct {
	Cfg, Guard, Ticket *object
	Patch              []byte
	Result, Harness    any
	BaseFiles          []export.File    // regular files of in/base.tar
	BaseSkipped        []string         // entries that ReadFiles left out
	BaseLinks          []string         // the links of in/base.tar
	ApplyError         string           // from `git apply`, or ""
	Applied            map[string]Texts // by path, as Git writes it
	Secrets            []string         // the running step's own secret values (publish passes them)
}

// Texts is a file before and after the patch.
type Texts struct{ Before, After []byte }

// Failure is one line of the verdict.
type Failure struct{ Check, Detail string }

type report struct{ failures []Failure }

func (r *report) fail(check, detail string) {
	if !utf8.ValidString(detail) { // a repo path that verdict.json cannot hold
		detail = pycompat.Printable(detail)
	}
	r.failures = append(r.failures, Failure{check, pycompat.Truncate(detail, 500)})
}

// Verdict is the content of out/verdict.json.
func Verdict(failures []Failure) *object {
	list := []any{}
	for _, f := range failures {
		item := strictjson.NewObject()
		item.Set("check", f.Check)
		item.Set("detail", f.Detail)
		list = append(list, item)
	}
	out := strictjson.NewObject()
	out.Set("version", big.NewInt(1))
	out.Set("ok", len(failures) == 0)
	out.Set("failures", list)
	return out
}

// evaluation is one run of Evaluate.
type evaluation struct {
	Inputs
	report
	phase, change string
	block         *object
}

// number is a whole number of the config; a larger one stays large.
func number(v any) (int64, bool) {
	switch t := v.(type) {
	case *big.Int:
		if t.IsInt64() {
			return t.Int64(), true
		}
		return int64(t.Sign()) << 62, true
	case bool: // Python counts a boolean as a whole number
		if t {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func (x *evaluation) cap(name string) int64 {
	n, _ := number(roles.Section(x.Cfg, "caps").Value(name))
	return n
}

func compile(patterns []string) ([]*pattern.Regex, error) {
	var out []*pattern.Regex
	for _, p := range patterns {
		re, why := pattern.Compile(p, true)
		if why != "" {
			return nil, exits.Fail(exits.ConfigInvalid, "path regex %s: %s", pycompat.Repr(p), why)
		}
		out = append(out, re)
	}
	return out, nil
}

func (x *evaluation) keyAndRef() error {
	key, why := pattern.Compile(roles.Text(x.Cfg, "key_pattern"), false)
	if why != "" {
		return exits.Fail(exits.ConfigInvalid, "key_pattern: %s", why)
	}
	if !key.FullMatch(roles.Text(x.Guard, "key")) {
		x.fail("key_pattern", "key "+pycompat.Repr(roles.Text(x.Guard, "key"))+" does not match key_pattern")
	}
	if ref := roles.Text(x.Guard, "ref"); ref != roles.Text(roles.Section(x.Cfg, "git_host"), "default_branch") {
		x.fail("ref", "run ref "+ref+" is not the default branch")
	}
	if enabled, _ := x.Cfg.Value("enabled").(bool); !enabled {
		x.fail("kill_switch", "enabled is false")
	}
	want := roles.Text(x.Guard, "tickethash")
	if roles.Text(x.Ticket, "tickethash") != want ||
		markers.TicketHash(roles.Text(x.Ticket, "title"), roles.Text(x.Ticket, "body")) != want {
		x.fail("ticket_hash", "in/ticket.json does not match the hash in in/guard.json")
	}
	return nil
}

// harness: out/harness.json must exist and stay within limits.
func (x *evaluation) harness() {
	h, isObject := x.Harness.(*object)
	calls, isList := h.Value("calls").([]any)
	if x.phase == "intent" {
		// 7.7: one read-only call with no tools. No call at all only when a
		// fixed check already said not_ready: `ready` needs the model's answer.
		if !isObject || !isList || len(calls) > 1 {
			x.fail("events", "out/harness.json is missing or holds more than one call")
			return
		}
		if tools, ok := h.Value("tools").([]any); !ok || len(tools) > 0 || h.Value("mode") != "read_only" {
			x.fail("forbidden_flags", "the intent review runs read-only with no tools")
		}
		result, _ := x.Result.(*object)
		ready := result.Value("verdict") == "ready"
		if ready && len(calls) == 0 {
			x.fail("events", "a ready verdict with no model call")
		}
		for _, c := range calls {
			if call, ok := c.(*object); !ok {
				x.fail("events", "unknown call record format")
			} else if ready && call.Value("is_error") != false {
				x.fail("events", "a ready verdict from a failed call")
			}
		}
		return
	}
	if !isObject || len(calls) == 0 {
		x.fail("events", "out/harness.json is missing or has no calls")
		return
	}
	for i, c := range calls {
		call, ok := c.(*object)
		turns, whole := number(call.Value("turns"))
		if !ok || call.Value("turns") != nil && !whole {
			x.fail("events", "call "+strconv.Itoa(i+1)+": unknown record format")
			continue
		}
		if limit := x.cap("max_turns"); whole && turns > limit {
			x.fail("caps", "call "+strconv.Itoa(i+1)+": "+text(call.Value("turns"))+
				" turns; the cap is "+strconv.FormatInt(limit, 10))
		}
	}
	// The tools the run used must be exactly what this config maps to (forbidden
	// flags and env are fixed in the adapter, so the tool list is what can drift).
	mode, key := "plan", "plan_tools"
	if x.phase == "build" || x.phase == "test" {
		mode, key = "build", "build_tools"
	}
	entries, _ := x.block.Value(key).([]any)
	want, err := claudecode.MapTools(entries, x.change, mode, false)
	if err != nil {
		x.fail("forbidden_flags", "tool entries do not map: "+err.Error())
		return
	}
	have, ok := h.Value("tools").([]any)
	if !ok || !slices.EqualFunc(want.Allowed, have, func(w string, v any) bool { return v == w }) {
		x.fail("forbidden_flags", "out/harness.json tools differ from the config's tool list")
	}
}

// text is Python's str() of a whole number or a boolean.
func text(v any) string {
	switch t := v.(type) {
	case *big.Int:
		return t.String()
	case bool:
		if t {
			return "True"
		}
		return "False"
	}
	return ""
}

var allowedKinds = map[string][]string{"intent": {"assess"}, "spec": {"spec", "questions"},
	"plan": {"plan", "questions"}, "build": {"build", "questions"}}

func (x *evaluation) result() {
	if x.Result == nil {
		x.fail("result_schema", "out/result.json is missing")
		return
	}
	settings := roles.Section(x.Cfg, "phases", x.phase)
	problems := runfiles.Result(x.Result, int(x.cap("max_question_chars")),
		roles.Text(settings, "eagerness") == "blockers")
	for _, p := range problems {
		x.fail("result_schema", p)
	}
	if len(problems) > 0 {
		return
	}
	res := x.Result.(*object)
	kind := roles.Text(res, "kind")
	if !slices.Contains(allowedKinds[x.phase], kind) {
		x.fail("result_schema", "kind "+kind+" is not allowed in the "+x.phase+" phase")
	}
	questions, _ := res.Value("questions").([]any)
	asks := func() {
		eagerness := roles.Text(settings, "eagerness")
		if eagerness == "never" || settings.Value("eagerness") == nil {
			x.fail("result_schema", "the "+x.phase+" phase asks no questions (eagerness never)")
		}
		limit, _ := number(settings.Value("max_questions"))
		if int64(len(questions)) > limit {
			shown := "None"
			if settings.Has("max_questions") {
				shown = text(settings.Value("max_questions"))
			}
			x.fail("result_schema", strconv.Itoa(len(questions))+" questions; the cap is "+shown)
		}
	}
	if kind == "assess" {
		if len(questions) > 0 {
			asks()
		}
		if len(x.Patch) > 0 {
			x.fail("spec_plan_scope", "an intent run writes no file: the core copies the section")
		}
	}
	if kind == "questions" {
		asks()
		if len(x.Patch) > 0 {
			x.fail("spec_plan_scope", "a questions result must come with an empty patch")
		}
	}
	if kind == "build" && len(x.Patch) == 0 {
		x.fail("build_scope", "a build result needs a patch that changes a file")
	}
	if change := res.Value("change"); change != nil && change != x.change {
		x.fail("result_schema", "change differs from the guard's change name")
	}
}

func normalize(path string) string { return norm.NFKC.String(path) }

var allowedModes = []string{"100644", "100755"}

func (x *evaluation) patchShape(changes []patch.FileChange) {
	for _, ch := range changes {
		if !pattern.IsSafeRelative(ch.Path) {
			x.fail("patch_validation", ch.Path+": unsafe path")
		}
		if bad := badChar(ch.Path); bad != "" {
			x.fail("invisible_characters", pycompat.Repr(ch.Path)+": path holds "+bad)
		} else if normalize(ch.Path) != ch.Path {
			x.fail("patch_validation", pycompat.Repr(ch.Path)+": path changes under NFKC")
		}
		if ch.Binary {
			x.fail("patch_validation", ch.Path+": binary change")
		}
		for _, mode := range []string{ch.OldMode, ch.NewMode} {
			if mode != "" && !slices.Contains(allowedModes, mode) {
				kind := "mode " + mode
				switch mode {
				case "120000":
					kind = "symlink"
				case "160000":
					kind = "submodule"
				}
				x.fail("patch_validation", ch.Path+": "+kind)
			}
		}
		if ch.Status == "added" && ch.OldMode != "" {
			x.fail("patch_validation", ch.Path+": an added file has an old mode")
		}
		if ch.Status == "deleted" && ch.NewMode != "" {
			x.fail("patch_validation", ch.Path+": a deleted file has a new mode")
		}
		if ch.NewMode == "100755" && ch.OldMode != "100755" {
			x.fail("patch_validation", ch.Path+": new executable bit")
		}
		// Git can join lines that the checks see apart. A join loses a line (ADR-0051).
		if texts, ok := x.Applied[ch.Path]; ok {
			want := lineCount(texts.Before) + len(ch.Added) - len(ch.Removed)
			if got := lineCount(texts.After); got != want {
				x.fail("patch_validation", ch.Path+": "+strconv.Itoa(got)+" lines after the patch, not "+strconv.Itoa(want))
			}
		}
	}
	if x.ApplyError != "" {
		x.fail("patch_only", "the patch does not apply to a fresh export: "+x.ApplyError)
	}
	if limit := x.cap("max_patch_bytes"); int64(len(x.Patch)) > limit {
		x.fail("size", "patch is "+strconv.Itoa(len(x.Patch))+" bytes; the cap is "+strconv.FormatInt(limit, 10))
	}
}

var names = re(`\A[` + letter + `0-9._/-]+\z`)

func (x *evaluation) scope(changes []patch.FileChange) error {
	protected, err := compile(roles.Strings(x.Cfg, "protected_paths"))
	if err != nil {
		return err
	}
	harness, err := compile(shipped.CoreHarnessPaths)
	if err != nil {
		return err
	}
	docs, err := compile(roles.Strings(x.block, "doc_paths"))
	if err != nil {
		return err
	}
	changeRE, why := pattern.Compile(roles.Text(x.block, "spec_change_re"), false)
	if why != "" {
		return exits.Fail(exits.ConfigInvalid, "spec_change_re: %s", why)
	}

	writesSpec := x.phase == "spec" || x.phase == "plan"
	for _, ch := range changes {
		if pattern.MatchesAny(ch.Path, harness) {
			x.fail("protected_paths", ch.Path+": harness config")
		} else if pattern.MatchesAny(ch.Path, protected) && !(writesSpec && pattern.MatchesAny(ch.Path, docs)) {
			x.fail("protected_paths", ch.Path+": protected path")
		}
	}

	switch {
	case writesSpec:
		wanted, err := compile(roles.Strings(x.block, x.phase+"_files"))
		if err != nil {
			return err
		}
		added := map[string]bool{}
		for _, ch := range changes {
			group, rel, ok := changeRE.MatchPrefix(ch.Path)
			if !ok || group != x.change {
				x.fail("spec_plan_scope", ch.Path+": outside the change folder of "+x.change)
				continue
			}
			if ch.Status != "added" {
				x.fail("spec_plan_scope", ch.Path+": a "+x.phase+" run only adds files")
			}
			if !names.MatchString(ch.Path) {
				x.fail("spec_plan_scope", ch.Path+": file name outside [a-z0-9._/-]")
			}
			if !pattern.MatchesAny(rel, wanted) {
				x.fail("spec_plan_scope", ch.Path+": not a "+x.phase+" file")
			}
			added[rel] = true
		}
		result, _ := x.Result.(*object)
		if kind := result.Value("kind"); len(changes) > 0 || kind == "spec" || kind == "plan" {
			for _, name := range roles.Strings(x.block, x.phase+"_required") {
				if !added[name] {
					x.fail("spec_plan_scope", "required file "+name+" is missing")
				}
			}
		}
	case x.phase == "build" || x.phase == "test":
		build, err := compile(roles.Strings(x.Cfg, "build_paths"))
		if err != nil {
			return err
		}
		tasks := ""
		if roles.Text(x.Guard, "framework") == "openspec" {
			tasks = "openspec/changes/" + x.change + "/tasks.md"
		}
		for _, ch := range changes {
			if ch.Path == tasks && x.block.Value("build_writable_spec") == "task check-offs" && onlyCheckoffs(ch, x.Applied) {
				continue
			}
			if _, _, ok := changeRE.MatchPrefix(ch.Path); ok || pattern.MatchesAny(ch.Path, docs) {
				x.fail("build_scope", ch.Path+": approved intent, spec and plan files stay as approved (7.4)")
			} else if !pattern.MatchesAny(ch.Path, build) {
				x.fail("build_scope", ch.Path+": outside build_paths")
			}
		}
	}
	return nil
}

func lineCount(data []byte) int {
	n := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// onlyCheckoffs says that each line stays in its place: unchanged, or checked
// off (ADR-0052).
func onlyCheckoffs(ch patch.FileChange, applied map[string]Texts) bool {
	texts, ok := applied[ch.Path]
	if ch.Status != "modified" || !ok {
		return false
	}
	before, after := strings.Split(string(texts.Before), "\n"), strings.Split(string(texts.After), "\n")
	if len(before) != len(after) {
		return false
	}
	for i, old := range before {
		if old == after[i] {
			continue
		}
		mo, mn := checkbox.FindStringSubmatch(old), checkbox.FindStringSubmatch(after[i])
		if mo == nil || mn == nil || mo[1] != mn[1] || mo[3] != mn[3] || mo[2] != " " {
			return false
		}
	}
	return true
}

func (x *evaluation) tokens() []string {
	var out []string
	for _, s := range x.Secrets {
		if utf8.RuneCountInString(s) >= 8 {
			out = append(out, s)
		}
	}
	return out
}

func (x *evaluation) content(changes []patch.FileChange) {
	tokens := x.tokens()
	for _, ch := range changes {
		deliverable := x.phase == "spec" || x.phase == "plan" ||
			strings.HasSuffix(pycompat.Lower(ch.Path), ".md") && x.phase == "test"
		for n, line := range ch.Added {
			where := ch.Path + " (added line " + strconv.Itoa(n+1) + ")"
			if bad := badChar(line); bad != "" {
				x.fail("invisible_characters", where+": "+bad)
			}
			if isSecret(line, tokens) {
				x.fail("secret_scan", where+": looks like a secret")
			}
			if start := pycompat.LStrip(line); strings.HasPrefix(start, "FACTORY v") || strings.HasPrefix(start, "[AI]") {
				x.fail("marker_forgery", where+": starts like a factory marker")
			}
			if !deliverable {
				continue
			}
			if strings.Contains(line, "<!--") {
				x.fail("rendered_content", where+": HTML comment")
			} else if rawHTML.MatchString(line) {
				x.fail("rendered_content", where+": raw HTML")
			}
			if entity.MatchString(line) {
				x.fail("rendered_content", where+": HTML entity reference")
			}
			if wwwAutolink.MatchString(line) {
				x.fail("rendered_content", where+": link to another host")
			}
			for _, at := range schemes(line) {
				if !strictGithub.MatchString(line[at:]) {
					x.fail("rendered_content", where+": link to another host")
				}
			}
		}
		if deliverable {
			added := lf(strings.Join(ch.Added, "\n"))
			linkRules(added, ch.Path, &x.report)
			if hasSplitHTML(added) {
				x.fail("rendered_content", ch.Path+": raw HTML")
			}
		}
	}
}

// items are the values a Python `for` over `result.get(name) or []` gives. It
// fails on a value Python cannot loop over.
func items(v any) ([]any, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case []any:
		return t, nil
	case string:
		var out []any
		for _, r := range t {
			out = append(out, string(r))
		}
		return out, nil
	case *object:
		var out []any
		for _, k := range t.Keys {
			out = append(out, k)
		}
		return out, nil
	case bool:
		if !t {
			return nil, nil
		}
	case float64:
		if t == 0 {
			return nil, nil
		}
	case *big.Int:
		if t.Sign() == 0 {
			return nil, nil
		}
	}
	return nil, errors.New("out/result.json: cannot read the posted text")
}

// postedTexts is the agent text that publish would post: question and
// assumption texts, and assess reasons.
func postedTexts(result any) ([]string, error) {
	doc, ok := result.(*object)
	if !ok {
		return nil, nil
	}
	reasons, err := items(doc.Value("reasons"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, v := range reasons {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	for _, name := range []string{"questions", "assumptions"} {
		list, err := items(doc.Value(name))
		if err != nil {
			return nil, err
		}
		for _, v := range list {
			item, _ := v.(*object)
			for _, key := range []string{"text", "suggested", "blocks"} {
				if s, ok := item.Value(key).(string); ok {
					out = append(out, s)
				}
			}
		}
	}
	return out, nil
}

func (x *evaluation) posted() error {
	texts, err := postedTexts(x.Result)
	if err != nil {
		return err
	}
	total := 0
	for _, t := range texts {
		total += utf8.RuneCountInString(t)
	}
	if limit := x.cap("max_comment_chars"); int64(total) > limit {
		x.fail("size", "posted text is "+strconv.Itoa(total)+" characters; the cap is "+strconv.FormatInt(limit, 10))
	}
	tokens := x.tokens()
	windows := map[string]bool{}
	for _, t := range texts {
		postedText(lf(t), tokens, &x.report)
	}
	// Copy detector (12.5): 40 non-whitespace characters from a base file,
	// unless they also occur in the ticket text.
	for _, t := range texts {
		copyWindows(t, windows)
	}
	if len(windows) == 0 {
		return nil
	}
	ticket := squeezedLines(roles.Text(x.Ticket, "title") + "\n" + roles.Text(x.Ticket, "body"))
	for w := range windows {
		if strings.Contains(ticket, w) {
			delete(windows, w)
		}
	}
	for _, file := range x.BaseFiles {
		if len(windows) == 0 || !utf8.Valid(file.Data) {
			continue
		}
		data := squeezedLines(string(file.Data))
		for w := range windows {
			if strings.Contains(data, w) {
				x.fail("posted_text", "posted text copies code from "+file.Name)
				return nil
			}
		}
	}
	return nil
}

var wrappers = []string{"sh", "bash", "zsh", "dash", "fish", "env", "sudo", "xargs", "eval", "exec", "nohup", "timeout"}
var inlineFlags = []string{"-c", "-e", "--eval", "-Command", "/c", "-r", "--exec"}

func (x *evaluation) testCommand() {
	if x.phase != "build" && x.phase != "test" {
		return
	}
	cmd, ok := x.Cfg.Value("test_command").(string)
	if !ok || pycompat.Strip(cmd) == "" {
		x.fail("test_command", "test_command is not set")
		return
	}
	if strings.ContainsAny(cmd, shellMeta) {
		x.fail("test_command", "test_command holds shell metacharacters")
		return
	}
	argv, err := pycompat.ShlexSplit(cmd)
	if err != nil {
		x.fail("test_command", "test_command does not split")
		return
	}
	prog := ""
	if len(argv) > 0 {
		for _, part := range strings.Split(argv[0], "/") {
			if part != "" && part != "." {
				prog = part
			}
		}
	}
	if slices.Contains(wrappers, pycompat.Lower(prog)) || len(argv) > 1 &&
		slices.ContainsFunc(argv[1:], func(a string) bool { return slices.Contains(inlineFlags, a) }) {
		x.fail("test_command", "test_command uses a wrapper or inline code")
	}
}

var harnessSettings = re(`(?i)(^|/)\.claude/sett[iİı]ngs(\.local)?\.json\n?\z`)

// Loosens is one rule for check (12.8) and the assessment (13.6). It parses the
// JSON, so escapes cannot hide a value. A link or other non-file at the path
// fails too (isFile false), and so does JSON that does not parse.
func Loosens(name string, data []byte, isFile bool) bool {
	if !harnessSettings.MatchString(name) {
		return false
	}
	if !isFile || !utf8.Valid(data) || strings.HasPrefix(string(data), "\ufeff") {
		return true
	}
	doc, err := strictjson.ParseLenient(string(data))
	if err != nil {
		return true
	}
	var walk func(v any) bool
	walk = func(v any) bool {
		switch t := v.(type) {
		case *object:
			return slices.ContainsFunc(t.Keys, func(k string) bool { return walk(k) || walk(t.Value(k)) })
		case []any:
			return slices.ContainsFunc(t, walk)
		case string:
			folded := pycompat.Casefold(t)
			return strings.Contains(folded, "dangerously") || strings.Contains(folded, "bypasspermissions")
		}
		return false
	}
	o, _ := doc.(*object)
	mode, _ := roles.Section(o, "permissions").Value("defaultMode").(string)
	folded := pycompat.Casefold(mode)
	return walk(doc) || folded == "bypasspermissions" || folded == "acceptedits"
}

// configScan: harness config in the base export that would loosen permissions
// (9.3). Runs are bare and restricted, so project settings, hooks and MCP
// servers do not load. A setting that turns permissions off still fails.
func (x *evaluation) configScan() {
	for _, file := range x.BaseFiles {
		if Loosens(file.Name, file.Data, true) {
			x.fail("harness_config_scan", file.Name+": loosens permissions")
		}
	}
	for _, name := range x.BaseSkipped {
		if Loosens(name, nil, false) {
			x.fail("harness_config_scan", name+": harness settings that are a link or too large to read")
		}
	}
	for _, name := range x.BaseLinks {
		if IsClaudeFolder(name) {
			x.fail("harness_config_scan", name+": a link named .claude hides harness settings")
		}
	}
}

// IsClaudeFolder says whether the last part is `.claude`, however a filesystem
// may write it (ADR-0057).
func IsClaudeFolder(path string) bool {
	return export.Folded(path[strings.LastIndexByte(path, '/')+1:]) == ".claude"
}

// Evaluate runs every row.
func Evaluate(in Inputs) ([]Failure, error) {
	x := &evaluation{Inputs: in, phase: roles.Text(in.Guard, "phase"), change: roles.Text(in.Guard, "change")}
	x.block = roles.Section(in.Cfg, "frameworks", roles.Text(in.Guard, "framework"))
	if x.block == nil {
		return nil, exits.Fail(exits.Crash, "the config has no framework %s",
			pycompat.Repr(roles.Text(in.Guard, "framework")))
	}
	if err := x.keyAndRef(); err != nil {
		return nil, err
	}
	x.configScan()
	x.harness()
	x.result()
	changes, err := patch.Parse(x.Patch)
	if err != nil {
		x.fail("patch_validation", "cannot read the patch: "+err.Error())
	}
	x.patchShape(changes)
	if err := x.scope(changes); err != nil {
		return nil, err
	}
	x.content(changes)
	if err := x.posted(); err != nil {
		return nil, err
	}
	x.testCommand()
	return x.failures, nil
}

// Required loads an input file that the factory wrote itself.
func Required(path, name string, valid func(any) []string) (*object, error) {
	doc, err := strictjson.LoadFile(path)
	if err != nil {
		return nil, exits.Fail(exits.Crash, "%s: %s", name, err)
	}
	if problems := valid(doc); len(problems) > 0 {
		return nil, exits.Fail(exits.Crash, "%s: %s", name, strings.Join(problems[:min(5, len(problems))], "; "))
	}
	return doc.(*object), nil
}

// Optional loads agent output. A missing or unreadable file is a check failure,
// not a crash: it reads as `{"unreadable": true}`.
func Optional(path string) any {
	doc, err := strictjson.LoadFile(path)
	if err != nil {
		unreadable := strictjson.NewObject()
		unreadable.Set("unreadable", true)
		return unreadable
	}
	return doc
}

// Scratch makes a fresh export of base in a new folder below parent, and Git
// with a baseline over it. The caller removes dir.
func Scratch(base, parent, prefix, pathEnv string) (dir string, git *export.Git, err error) {
	// Git gets this folder as its Git folder, so it must be absolute.
	if parent, err = filepath.Abs(parent); err != nil {
		return "", nil, err
	}
	if dir, err = os.MkdirTemp(parent, prefix); err != nil {
		return "", nil, err
	}
	exp, home := filepath.Join(dir, "export"), filepath.Join(dir, "home")
	if err = errors.Join(os.Mkdir(exp, 0o700), os.Mkdir(home, 0o700)); err != nil {
		return dir, nil, err
	}
	if _, err = export.Unpack(base, exp); err != nil {
		return dir, nil, err
	}
	if git, err = export.NewGit(filepath.Join(dir, "git"), exp, home, pathEnv); err != nil {
		return dir, nil, err
	}
	_, err = git.Baseline()
	return dir, git, err
}

// Compared are the paths whose lines can be compared. A binary change, another
// mode or an unsafe path fails the shape row.
func Compared(changes []patch.FileChange) []string {
	allowed := func(mode string) bool { return mode == "" || slices.Contains(allowedModes, mode) }
	var paths []string
	for _, ch := range changes {
		if !ch.Binary && pattern.IsSafeRelative(ch.Path) && allowed(ch.OldMode) && allowed(ch.NewMode) {
			paths = append(paths, ch.Path)
		}
	}
	return paths
}

// Pairs joins the files before and after the patch.
func Pairs(paths []string, before, after map[string][]byte) map[string]Texts {
	applied := map[string]Texts{}
	for _, path := range paths {
		applied[path] = Texts{before[path], after[path]}
	}
	return applied
}

// ApplyPatch applies the patch to a scratch export (6.7). It returns Git's
// reason if the patch does not apply, else each text file before and after.
func ApplyPatch(git *export.Git, patchPath string, data []byte) (string, map[string]Texts, error) {
	changes, _ := patch.Parse(data)
	paths := Compared(changes)
	before, err := git.Blobs(paths)
	if err != nil {
		return "", nil, err
	}
	if reason := git.Apply(patchPath); reason != "" {
		return reason, nil, nil
	}
	after, err := git.Blobs(paths)
	if err != nil {
		return "", nil, err
	}
	return "", Pairs(paths, before, after), nil
}

func applyPatch(base, patchPath string, data []byte, parent, pathEnv string) (string, map[string]Texts, error) {
	dir, git, err := Scratch(base, parent, "factory-check-", pathEnv)
	if dir != "" {
		defer os.RemoveAll(dir)
	}
	if err != nil {
		return "", nil, err
	}
	// Git runs in the export, so a relative path does not open. Python does the
	// same (docs/notes/go-port-choices.md).
	return ApplyPatch(git, patchPath, data)
}

// ReadBase reads the base export for the rows. A broken tar fails the check,
// never passes it.
func ReadBase(tarPath string) ([]export.File, []string, []string, error) {
	files, skipped, links, err := export.ReadFiles(tarPath)
	if err != nil {
		return nil, nil, nil, exits.Fail(exits.CheckFailed, "in/base.tar: ReadError")
	}
	return files, skipped, links, nil
}

// Step is the check step over workdir. cfg is valid and effective. It writes
// nothing and returns the failures of the verdict.
func Step(cfg *object, workdir, pathEnv string) ([]Failure, error) {
	indir, outdir := filepath.Join(workdir, "in"), filepath.Join(workdir, "out")
	guard, err := Required(filepath.Join(indir, "guard.json"), "in/guard.json", runfiles.Guard)
	if err != nil {
		return nil, err
	}
	phase := roles.Text(guard, "phase")
	if !slices.Contains([]string{"intent", "spec", "plan", "build"}, phase) {
		return nil, exits.Fail(exits.Crash, "factory check: the %s phase is not built yet", phase)
	}
	ticket, err := Required(filepath.Join(indir, "ticket.json"), "in/ticket.json", runfiles.Ticket)
	if err != nil {
		return nil, err
	}
	if _, err := Required(filepath.Join(indir, "comments.json"), "in/comments.json", runfiles.Comments); err != nil {
		return nil, err
	}
	in := Inputs{Cfg: cfg, Guard: guard, Ticket: ticket}
	base := filepath.Join(indir, "base.tar")
	if phase == "intent" {
		base = "" // an intent run gets no code (7.7)
	} else if !isFile(base) {
		return nil, exits.Fail(exits.Crash, "in/base.tar is missing")
	}

	patchPath := filepath.Join(outdir, "patch")
	hasPatch := isFile(patchPath)
	if hasPatch {
		if in.Patch, err = os.ReadFile(patchPath); err != nil {
			return nil, err
		}
	}
	in.Result = Optional(filepath.Join(outdir, "result.json"))
	in.Harness = Optional(filepath.Join(outdir, "harness.json"))
	if base != "" {
		if in.BaseFiles, in.BaseSkipped, in.BaseLinks, err = ReadBase(base); err != nil {
			return nil, err
		}
		if len(in.Patch) > 0 {
			if in.ApplyError, in.Applied, err = applyPatch(base, patchPath, in.Patch, workdir, pathEnv); err != nil {
				return nil, err
			}
		}
	}
	failures, err := Evaluate(in)
	if err != nil {
		return nil, err
	}
	if !hasPatch {
		failures = append(failures, Failure{"patch_only", "out/patch is missing"})
	}
	return failures, nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
