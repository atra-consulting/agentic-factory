// Package doctor is `factory doctor` (13.3), as factory/doctor.py: a
// deterministic, read-only setup check.
//
// No harness call, no write. It reads committed files as Git blobs. It checks
// what it can from the repo alone; every check that needs the host or tracker
// API fails as "cannot verify here", since 13.3 says a check doctor cannot
// verify fails. Exit 0 when all pass, 3 when any fails.
package doctor

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/assess"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/dod"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/repoblob"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/workflow"
)

const assessmentRel = ".factory/assessment.md"

var (
	workflows = []string{".github/workflows/factory.yml", ".github/workflows/factory-events.yml"}
	// What CODEOWNERS must cover (13.1): code, the factory folder, CI files,
	// and itself.
	mustOwn  = []string{"src/example.txt", ".factory/config.json", ".github/workflows/factory.yml"}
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

// ownerMatches reads a CODEOWNERS pattern, gitignore-like, simplified and
// fail-closed.
func ownerMatches(pattern, path string) bool {
	anchored := strings.HasPrefix(pattern, "/")
	pat := strings.TrimLeft(pattern, "/")
	if strings.HasSuffix(pat, "/") {
		pat += "**"
	}
	if pat == "*" || pat == "**" {
		return true
	}
	candidates := []string{path}
	if !anchored && !strings.Contains(strings.TrimRight(pat, "*"), "/") {
		for rest, ok := path, true; ; {
			if _, rest, ok = strings.Cut(rest, "/"); !ok {
				break
			}
			candidates = append(candidates, rest)
		}
	}
	return slices.ContainsFunc(candidates, func(c string) bool {
		return pycompat.FnMatch(c, pat) || strings.HasSuffix(pat, "/**") && strings.HasPrefix(c, pat[:len(pat)-2])
	})
}

// CodeownersCover: the last matching line wins; it must name at least one
// owner.
func CodeownersCover(text, path string) bool {
	owned := false
	for _, line := range pycompat.SplitLines(text) {
		line, _, _ = strings.Cut(line, "#")
		if parts := pycompat.Fields(line); len(parts) > 0 && ownerMatches(parts[0], path) {
			owned = len(parts) > 1
		}
	}
	return owned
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
	if cfg != nil {
		report, err := config.Validate(cfg, "")
		if err != nil {
			return nil, err
		}
		nulls = report.Nulls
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

	// CODEOWNERS on the default branch (13.1).
	owners, hasOwners, ownPath := "", false, ""
	for _, path := range assess.CodeownersPaths {
		if !hasOwners {
			if owners, hasOwners, err = blobs.ReadText(path); err != nil {
				return nil, err
			}
		}
		if ownPath == "" {
			_, found, err := blobs.Read(path, repoblob.MaxBlob)
			if err != nil {
				return nil, err
			}
			if found {
				ownPath = path
			}
		}
	}
	if !hasOwners {
		add(false, "CODEOWNERS", "no CODEOWNERS file")
	} else {
		var uncovered []string
		for _, path := range append(slices.Clone(mustOwn), ownPath) {
			if !CodeownersCover(owners, path) {
				uncovered = append(uncovered, path)
			}
		}
		add(len(uncovered) == 0, "CODEOWNERS covers code, .factory/, CI files and itself", strings.Join(uncovered, ", "))
	}

	// Workflow files (text lint). The events workflow turns GitHub issue events
	// into runs; YouTrack runs start by hand, so it has none.
	githubTickets := true
	if o, ok := cfg.(*strictjson.Object); ok {
		githubTickets = config.Section(o.Value("tracker")).Value("type") != "youtrack"
	}
	files := workflows
	if !githubTickets {
		files = workflows[:1]
	}
	for _, path := range files {
		body, found, err := blobs.ReadText(path)
		if err != nil {
			return nil, err
		}
		if !found {
			add(false, "workflow "+path, "missing")
			continue
		}
		lint := workflow.Lint(body, strings.HasSuffix(path, "/factory.yml"))
		add(len(lint.Failures) == 0, "workflow "+path, strings.Join(first(lint.Failures, 5), "; "))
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
		// Python prints the rows before it fails on a lone surrogate from a
		// config key.
		if !utf8.ValidString(r.Detail) {
			io.WriteString(out, text.String())
			return exits.Crash, errors.New("a result holds text that is not UTF-8")
		}
		mark, detail := "ok  ", ""
		if !r.OK {
			mark = "FAIL"
			failed++
		}
		if r.Detail != "" {
			detail = ": " + r.Detail
		}
		fmt.Fprintf(&text, "%s  %s%s\n", mark, r.Check, detail)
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
