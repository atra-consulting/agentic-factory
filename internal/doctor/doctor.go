// Package doctor is `factory doctor` (13.3), as factory/doctor.py: a
// deterministic, read-only setup check.
//
// No harness call, no write. It reads committed files as Git blobs. It checks
// what it can from the repo alone; every check that needs the host or tracker
// API fails as "cannot verify here", since 13.3 says a check doctor cannot
// verify fails. Exit 0 when all pass, 3 when any fails.
package doctor

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/assess"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/dod"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/repoblob"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/workflow"
)

const assessmentRel = ".factory/assessment.md"

var (
	workflows = []string{".github/workflows/factory.yml", ".github/workflows/factory-events.yml"}
	// What CODEOWNERS must cover (13.1): code, the factory folder and CI files.
	// Then itself, and every committed file of those kinds.
	mustOwn = []string{"src/example.txt", "src/a/example.txt", ".factory/config.json", ".factory/dod/build.md",
		".github/workflows/factory.yml", ".github/workflows/factory-events.yml"}
	ownerWord = regexp.MustCompile(`\A(?:@[A-Za-z0-9][A-Za-z0-9_-]*|@[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+` +
		`|[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,})\z`)
	hostOnly = []string{
		"Required factory status, project checks and code-owner review on the default branch",
		"No repo or org secrets outside default-branch-only environments; read-only default workflow token",
		"Stale-approval dismissal and approval of the most recent push",
		"Egress from the agent, test and project jobs on factory branches is closed, behind the proxy",
		"Each spec and plan approver has triage access",
		"The bot ID matches the tracker's whoami",
		"Harness and framework versions in the images match the pins",
	}
)

// Result is one row.
type Result struct {
	OK            bool
	Check, Detail string
}

// rule is one CODEOWNERS line: the pattern's parts, and whether it names owners.
type rule struct {
	parts             [][]rune
	folderOnly, owned bool
}

// codeownersRules reads CODEOWNERS as GitHub does (ADR-0055). Unclear syntax
// is an error.
func codeownersRules(text string) ([]rule, error) {
	var rules []rule
	for number, line := range strings.Split(text, "\n") {
		unsupported := fmt.Errorf("line %d is not supported", number+1)
		code, _, _ := strings.Cut(strings.TrimSuffix(line, "\r"), "#")
		if strings.ContainsFunc(code, func(r rune) bool {
			// Control and whitespace characters.
			return strings.ContainsRune(`![\`, r) ||
				r != ' ' && r != '\t' && unicode.In(r, unicode.Cc, unicode.Zs, unicode.Zl, unicode.Zp)
		}) {
			return nil, unsupported
		}
		words := strings.FieldsFunc(code, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(words) == 0 {
			continue
		}
		pat, owners := words[0], words[1:]
		parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(pat, "/"), "/"), "/")
		if slices.ContainsFunc(parts, func(p string) bool { return p == "" || strings.Contains(p, "**") && p != "**" }) {
			return nil, unsupported
		}
		if !strings.HasPrefix(pat, "/") && len(parts) == 1 {
			parts = append([]string{"**"}, parts...) // no leading or inner slash: at any depth
		}
		r := rule{folderOnly: strings.HasSuffix(pat, "/")}
		for _, p := range parts {
			r.parts = append(r.parts, pycompat.PathRunes(p))
		}
		r.owned = len(owners) > 0 && !slices.ContainsFunc(owners, func(o string) bool { return !ownerWord.MatchString(o) })
		rules = append(rules, r)
	}
	return rules, nil
}

// segmentMatches is `*` and `?` inside one path part. It goes back to the last
// `*` only.
func segmentMatches(pat, name []rune) bool {
	i, j, star, mark := 0, 0, -1, 0
	for j < len(name) {
		switch {
		case i < len(pat) && pat[i] == '*':
			star, mark = i, j
			i++
		case i < len(pat) && (pat[i] == '?' || pat[i] == name[j]):
			i, j = i+1, j+1
		case star >= 0:
			mark++
			i, j = star+1, mark
		default:
			return false
		}
	}
	return !slices.ContainsFunc(pat[i:], func(r rune) bool { return r != '*' })
}

func (r rule) matches(names [][]rune) bool {
	// ends[k]: the pattern parts so far can cover the first k path parts.
	ends := make([]bool, len(names)+1)
	ends[0] = true
	for i, part := range r.parts {
		low := slices.Index(ends, true)
		if low < 0 {
			return false
		}
		next := make([]bool, len(names)+1)
		if string(part) == "**" {
			if i == len(r.parts)-1 { // at the end it needs at least one part
				low++
			}
			for k := low; k <= len(names); k++ {
				next[k] = true
			}
		} else {
			for k, name := range names {
				next[k+1] = ends[k] && segmentMatches(part, name)
			}
		}
		ends = next
	}
	if r.folderOnly {
		return slices.Contains(ends[:len(names)], true)
	}
	if last := r.parts[len(r.parts)-1]; r.owned && (slices.Contains(last, '*') || slices.Contains(last, '?')) {
		return ends[len(names)] // a wildcard names files; without owner, folders too
	}
	return slices.Contains(ends, true)
}

// covered: the last matching line wins; it must name an owner.
func covered(rules []rule, path string) bool {
	var names [][]rune
	for _, p := range strings.Split(path, "/") {
		names = append(names, pycompat.PathRunes(p))
	}
	for i := len(rules) - 1; i >= 0; i-- {
		if rules[i].matches(names) {
			return rules[i].owned
		}
	}
	return false
}

// CodeownersCover says whether this CODEOWNERS text gives path an owner.
func CodeownersCover(text, path string) (bool, error) {
	rules, err := codeownersRules(text)
	return covered(rules, path), err
}

// codeowners is the row for CODEOWNERS on the default branch (13.1). The first
// one there counts.
func codeowners(blobs *repoblob.Blobs, cfg any, problems []config.Problem) (Result, error) {
	i := slices.IndexFunc(assess.CodeownersPaths, func(p string) bool { _, listed := blobs.Index[p]; return listed })
	if i < 0 {
		return Result{false, "CODEOWNERS", "no CODEOWNERS file"}, nil
	}
	own := assess.CodeownersPaths[i]
	const check = "CODEOWNERS covers code, .factory/, CI files and itself"
	text, found, err := blobs.ReadText(own)
	if err != nil {
		return Result{}, err
	}
	if !found {
		return Result{false, check, fmt.Sprintf("%s is not a UTF-8 file of at most %d bytes", own, repoblob.MaxBlob)}, nil
	}
	if slices.ContainsFunc(problems, func(p config.Problem) bool {
		key, _, _ := strings.Cut(p.Path, "[")
		key, _, _ = strings.Cut(key, ".")
		return key == "build_paths"
	}) {
		return Result{false, check, "build_paths is not valid"}, nil
	}
	rules, err := codeownersRules(text)
	if err != nil {
		return Result{false, check, own + ": " + err.Error()}, nil
	}
	var build []*pattern.Regex
	o, _ := cfg.(*strictjson.Object)
	if v := config.Section(o).Value("build_paths"); config.Truthy(v) {
		for _, item := range config.Iterate(v) {
			p, _ := item.(string)
			rx, why := pattern.Compile(p, true)
			if why != "" {
				return Result{false, check, "build_paths is not valid"}, nil
			}
			build = append(build, rx)
		}
	}
	required := append(slices.Clone(mustOwn), own)
	for _, e := range blobs.Entries {
		if strings.HasPrefix(e.Path, ".factory/") || strings.HasPrefix(e.Path, ".github/workflows/") ||
			pattern.MatchesAny(e.Path, build) {
			required = append(required, e.Path)
		}
	}
	var uncovered []string
	seen := map[string]bool{}
	for _, path := range required {
		if !seen[path] && !covered(rules, path) {
			uncovered = append(uncovered, path)
			if len(uncovered) == 5 {
				break
			}
		}
		seen[path] = true
	}
	return Result{len(uncovered) == 0, check, strings.Join(uncovered, ", ")}, nil
}

func first[T any](items []T, n int) []T { return items[:min(n, len(items))] }

// Checks reads the commit at HEAD. A shape that Python cannot read panics with
// config.PyError.
func Checks(repo string, environ map[string]string) ([]Result, error) {
	blobs, err := repoblob.Open(repo, environ)
	if err != nil {
		return nil, err
	}
	defer blobs.Close()
	var out []Result
	add := func(ok bool, check, detail string) { out = append(out, Result{ok, check, detail}) }

	found, cfg, refusal, err := blobs.CommittedJSON(config.Rel)
	if err != nil {
		return nil, err
	}
	if refusal != "" {
		add(false, "config", strings.Replace(refusal, "the committed config is not JSON", "not JSON", 1))
	} else if !found {
		add(false, "config", "no committed .factory/config.json")
	}
	var nulls []string
	var problemList []config.Problem
	jobMinutes := "" // known only from a config that passes the schema
	if cfg != nil {
		report, err := config.Validate(cfg, "")
		if err != nil {
			return nil, err
		}
		nulls, problemList = report.Nulls, report.Problems
		var problems []string
		for _, p := range first(report.Problems, 5) {
			problems = append(problems, p.String())
		}
		add(report.OK(), "config schema", strings.Join(problems, "; "))
		o, isObject := cfg.(*strictjson.Object)
		if !isObject {
			panic(config.PyError("AttributeError"))
		}
		if report.OK() {
			effective, _, err := config.Effective(cfg)
			if err != nil {
				return nil, err
			}
			step := roles.Text(config.Section(effective.Value("caps")), "step_minutes")
			// A number too large for int fills no job limit, as it matches no line.
			jobMinutes = "none"
			if n, err := strconv.Atoi(step); err == nil && n <= 9999 {
				jobMinutes = strconv.Itoa(n + workflow.JobMargin)
			}
			env, _ := effective.Get("forbidden_env")
			add(config.Truthy(effective.Value("forbidden_flags")) && env != nil, "forbidden lists present", "")
			gates := config.Section(o.Value("gates"))
			var missing []string
			for _, key := range []string{"spec_approvers", "plan_approvers"} {
				if !config.Truthy(gates.Value(key)) {
					missing = append(missing, key)
				}
			}
			add(len(missing) == 0, "spec and plan approvers set", strings.Join(missing, ", "))
		}
		detail := ""
		if o.Value("enabled") != true {
			detail = "enabled is not true"
		}
		add(o.Value("enabled") == true, "enabled", detail)
	}

	// 13.8 on the committed files.
	var missing []string
	if o, _ := cfg.(*strictjson.Object); !o.Has("init") {
		missing = append(missing, "init block")
	}
	if len(nulls) > 0 {
		missing = append(missing, "null values: "+strings.Join(first(nulls, 5), ", "))
	}
	if _, found, err = blobs.Read(assessmentRel, repoblob.MaxBlob); err != nil {
		return nil, err
	} else if !found {
		missing = append(missing, assessmentRel)
	}
	add(len(missing) == 0, "init completed (13.8)", strings.Join(missing, "; "))
	if cfg != nil {
		findings, err := assess.Assess(blobs, cfg)
		if err != nil {
			return nil, err
		}
		var texts []string
		for _, f := range assess.Blockers(findings) {
			texts = append(texts, f.Text)
		}
		add(len(texts) == 0, "no assessment blocker (13.6)", strings.Join(first(texts, 3), "; "))
	}

	// Definition-of-done files (7.9).
	var bad []string
	for _, name := range shipped.DodFiles {
		body, found, err := blobs.ReadText(".factory/dod/" + name)
		if err != nil {
			return nil, err
		}
		if !found {
			bad = append(bad, name+" missing")
		} else if _, err := dod.Parse(body); err != nil {
			bad = append(bad, name+": "+err.Error())
		}
	}
	add(len(bad) == 0, "definition-of-done files", strings.Join(first(bad, 5), "; "))

	owned, err := codeowners(blobs, cfg, problemList)
	if err != nil {
		return nil, err
	}
	out = append(out, owned)

	// Workflow files: the shipped template (ADR-0054), then the text lint. The
	// events workflow turns GitHub issue events into runs; YouTrack runs start by
	// hand, so it needs none. One that is there runs all the same.
	githubTickets := true
	if o, ok := cfg.(*strictjson.Object); ok {
		githubTickets = config.Section(o.Value("tracker")).Value("type") != "youtrack"
	}
	for i, path := range workflows {
		if _, listed := blobs.Index[path]; i > 0 && !githubTickets && !listed {
			continue
		}
		body, found, err := blobs.ReadText(path)
		if err != nil {
			return nil, err
		}
		if !found {
			add(false, "workflow "+path, "missing")
			continue
		}
		name := path[strings.LastIndexByte(path, '/')+1:]
		line, err := workflow.FirstMismatch(name, body, jobMinutes)
		if err != nil {
			return nil, err
		}
		var failed []string
		if line > 0 {
			failed = append(failed, fmt.Sprintf("line %d differs from the shipped template", line))
		}
		if name == "factory.yml" && jobMinutes == "" {
			failed = append(failed, "the job limit needs a config that passes the schema")
		}
		lint := workflow.Lint(body, name == "factory.yml")
		failed = append(failed, lint.Failures...)
		add(len(failed) == 0, "workflow "+path, strings.Join(first(failed, 5), "; "))
		for _, warning := range lint.Warnings {
			add(true, "workflow "+path, "warning: "+warning)
		}
	}

	for _, item := range hostOnly {
		if !githubTickets && strings.Contains(item, "triage access") {
			continue // approvers are YouTrack users; repo roles do not apply
		}
		add(false, item, "cannot verify here: needs the host or tracker API (13.3)")
	}
	return out, nil
}

// Run prints the rows and gives the exit code.
func Run(repo string, environ map[string]string, out io.Writer) (int, error) {
	results, err := Checks(repo, environ)
	if err != nil {
		return exits.Crash, err
	}
	var text strings.Builder
	failed := 0
	for _, r := range results {
		mark, detail := "ok  ", ""
		if !r.OK {
			mark = "FAIL"
			failed++
		}
		if r.Detail != "" {
			detail = ": " + r.Detail
		}
		fmt.Fprintf(&text, "%s  %s\n", mark, pycompat.Printable(r.Check+detail))
	}
	code := 0
	if failed > 0 {
		code = exits.CheckFailed
		fmt.Fprintf(&text, "%d check(s) failed.\n", failed)
	} else {
		text.WriteString("All checks passed.\n")
	}
	if _, err := io.WriteString(out, text.String()); err != nil {
		return exits.Crash, err
	}
	return code, nil
}
