package config

// Carried over from tests/test_config.py.

import (
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const root = "../.."

func fixture(t *testing.T, name string) *strictjson.Object {
	t.Helper()
	v, err := strictjson.LoadFile(filepath.Join(root, "tests/fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*strictjson.Object)
}

func js(t *testing.T, text string) any {
	t.Helper()
	v, err := strictjson.Parse(text)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return v
}

// edit sets the dotted key path to the JSON value, or deletes it for "-".
func edit(t *testing.T, cfg *strictjson.Object, path, value string) {
	t.Helper()
	parts := strings.Split(path, ".")
	node := cfg
	for _, p := range parts[:len(parts)-1] {
		node = node.Value(p).(*strictjson.Object)
	}
	last := parts[len(parts)-1]
	if value != "-" {
		node.Set(last, js(t, value))
		return
	}
	node.Keys = slices.DeleteFunc(node.Keys, func(k string) bool { return k == last })
	rest := strictjson.NewObject()
	for _, k := range node.Keys {
		rest.Set(k, node.Value(k))
	}
	*node = *rest
}

// slice is the fixture config with the edits applied, as path and value pairs.
func slice(t *testing.T, edits ...string) *strictjson.Object {
	t.Helper()
	cfg := fixture(t, "github-slice.json")
	for i := 0; i < len(edits); i += 2 {
		edit(t, cfg, edits[i], edits[i+1])
	}
	return cfg
}

func validate(t *testing.T, cfg any, repo string) Report {
	t.Helper()
	r, err := Validate(cfg, repo)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func has(r Report, path string) bool {
	return slices.ContainsFunc(r.Problems, func(p Problem) bool { return p.Path == path })
}

func TestProblems(t *testing.T) {
	for _, tc := range []struct {
		path  string   // the problem path
		edits []string // path, value pairs
	}{
		{"surprise", []string{"surprise", "1"}},
		{"gates.auto_approve", []string{"gates.auto_approve", "true"}},
		{"harness.type", []string{"harness.type", `"cursor-cli"`}},
		{"version", []string{"version", "2"}},
		{"version", []string{"version", `"1"`}},
		{"version", []string{"version", "true"}},
		{"version", []string{"version", "null"}},
		{"version", []string{"version", "1.0"}},
		{"build_paths", []string{"build_paths", "-"}},
		{"caps.max_turns", []string{"caps", `{"max_turns": true}`}},
		{"build_paths[0]", []string{"build_paths", `["^src/(", "^ok/"]`}},
		{"build_paths[0]", []string{"build_paths", `["a{4294967296}"]`}},
		{"key_pattern", []string{"key_pattern", `"(["`}},
		{"key_pattern", []string{"key_pattern", `"` + strings.Repeat("(", 2000) + strings.Repeat(")", 2000) + `"`}},
		{"tracker.bot_account_id", []string{"tracker.bot_account_id", "null"}},
		{"git_host.default_branch", []string{"enabled", "false", "git_host.default_branch", "null"}},
		{"init", []string{"init", "-"}},
		{"tracker.site", []string{"tracker.site", `"https://example.atlassian.net"`}},
		{"tracker.site", []string{"tracker.type", `"jira-cloud"`, "tracker.repo", "-",
			"tracker.site", `"http://example.atlassian.net"`,
			"tracker.states.backlog", `"Backlog"`, "tracker.states.done", `"Done"`}},
		{"tracker.repo", []string{"tracker.repo", "-"}},
		{"tracker.states.plan_review", []string{"tracker.states.plan_review", "-"}},
		{"tracker.states.done", []string{"tracker.states.done", `"factory:done"`}},
		{"tracker.states.test", []string{"phases.test", `{"enabled": true}`}},
		{"tracker.states.spec_review", []string{"tracker.states.spec_review", `"Factory:Spec"`}},
		{"tracker.states.merged", []string{"tracker.states.merged", `"factory:merged"`}},
		{"tracker.comment_authors[0]", []string{"tracker.comment_authors", `["everyone"]`}},
		{"identities", []string{"identities", `{"abc": "12", "def": "12"}`}},
		{"identities.abc", []string{"identities", `{"abc": "x12"}`}},
		{"gates.spec_approvers", []string{"gates.spec_approvers", `"users:"`}},
		{"gates.spec_approvers", []string{"gates.spec_approvers", `"users:1, 2"`}},
		{"gates.spec_approvers", []string{"gates.spec_approvers", `"team:x"`}},
		{"gates.spec_approvers", []string{"gates.spec_approvers", `"users:1,1"`}},
		{"gates.spec_approvers", []string{"gates.spec_approvers", `"group:"`}},
		{"gates.risk_acceptance", []string{"gates.four_eyes", "false"}},
		{"gates.risk_acceptance.date", []string{"gates.four_eyes", "false", "gates.risk_acceptance",
			`{"who": "lead", "date": "18.12.2026", "reason": "two-person team"}`}},
		{"gates.readiness_file", []string{"gates.readiness_file", `"docs/ready.md"`}},
		{"gates.readiness_file", []string{"gates.readiness_file", `".factory/dod/.."`}},
		{"frameworks.openspec.install", []string{"frameworks.openspec.install", `["curl", "https://example.com/x.sh"]`}},
		{"frameworks.openspec.version", []string{"frameworks.openspec.version", `"latest"`}},
		{"frameworks.openspec.version", []string{"frameworks.openspec.version", `"^2.0.0"`}},
		{"frameworks.openspec.version", []string{"frameworks.openspec.version", `"2.x"`}},
		{"frameworks.openspec.version", []string{"frameworks.openspec.version", `"2.0"`}},
		{"frameworks.speckit.spec_change_re", []string{"frameworks.enabled", `["openspec", "speckit"]`}},
		{"frameworks.default", []string{"frameworks.default", `"bmad"`}},
		{"frameworks.default", []string{"enabled", "false", "frameworks", `{"enabled": null, "default": "kiro"}`}},
		{"frameworks.openspec.spec_change_re", []string{"frameworks.openspec.spec_change_re", `"^openspec/changes/"`}},
		{"frameworks.openspec.spec_main", []string{"frameworks.openspec.spec_main", `"../proposal.md"`}},
		{"frameworks.openspec.revise_prompt", []string{"frameworks.openspec.revise_prompt", "null"}},
		{"frameworks.speckit", []string{"frameworks.speckit", "null"}},
		{"frameworks.openspec.env.OPENSPEC_TELEMETRY",
			[]string{"frameworks.openspec.env", `{"OPENSPEC_TELEMETRY": "1"}`}},
		{"forbidden_env.SPECKIT_COPILOT_ALLOW_ALL_TOOLS",
			[]string{"forbidden_env", `{"SPECKIT_COPILOT_ALLOW_ALL_TOOLS": "1"}`}},
		{"frameworks.openspec.env.COPILOT_ALLOW_ALL",
			[]string{"frameworks.openspec.env", `{"COPILOT_ALLOW_ALL": "1"}`}},
		{"forbidden_env.NODE_OPTIONS", []string{"forbidden_env", `{"NODE_OPTIONS": "--require=/x"}`}},
		{"forbidden_env.ANTHROPIC_BASE_URL", []string{"forbidden_env", `{"ANTHROPIC_BASE_URL": ""}`}},
		{"forbidden_env.HOME", []string{"forbidden_env", `{"HOME": "/tmp"}`}},
		{"frameworks.openspec.forbidden_env.X_MODE", []string{"forbidden_env", `{"X_MODE": "safe"}`,
			"frameworks.openspec.forbidden_env", `{"X_MODE": "fast"}`}},
	} {
		if r := validate(t, slice(t, tc.edits...), ""); !has(r, tc.path) {
			t.Errorf("%q: no problem at %s, got %v", tc.edits, tc.path, r.Problems)
		}
	}
}

func TestAccepted(t *testing.T) {
	jira := []string{"tracker.type", `"jira-cloud"`, "tracker.repo", "-",
		"tracker.site", `"https://example.atlassian.net"`,
		"tracker.states.backlog", `"Backlog"`, "tracker.states.done", `"Done"`}
	for _, edits := range [][]string{
		nil,
		{"enabled", "false", "init", "-"},
		jira,
		{"phases.test", `{"enabled": true}`, "tracker.states.test", `"factory:test"`},
		{"tracker.comment_authors", `["gate1_actors", "group:org/devs"]`},
		{"gates.spec_approvers", `"users:1"`},
		{"gates.spec_approvers", `"users:a:b,c@d"`},
		{"gates.spec_approvers", `"group:org/team"`},
		{"gates.four_eyes", "false", "gates.risk_acceptance",
			`{"who": "lead", "date": "2026-12-18", "reason": "two-person team"}`},
		{"frameworks.openspec.spec_prompts", `["/opsx:propose {change} {ticket_block}"]`},
		{"frameworks.openspec.plan_tools",
			`["read", "edit", "write", "shell(openspec validate {change})", "shell(prefix:openspec list)"]`},
		{"forbidden_env", `{"MY_TOOL_YOLO": "", "COPILOT_ALLOW_ALL": ""}`},
		{"frameworks.openspec", "-"},
	} {
		if r := validate(t, slice(t, edits...), ""); !r.OK() || len(r.Nulls) > 0 {
			t.Errorf("%q: %v, nulls %v", edits, r.Problems, r.Nulls)
		}
	}
}

func TestReadinessFileMessage(t *testing.T) {
	r := validate(t, slice(t, "gates.readiness_file", `".factory/dod/.."`), "")
	want := Problem{"gates.readiness_file", "must be a relative file name with no `..`"}
	if !slices.Contains(r.Problems, want) {
		t.Error(r.Problems)
	}
}

// A config without a framework block gets the shipped one, pinned.
func TestTheShippedBlockIsPinnedAndPassesItsOwnChecks(t *testing.T) {
	without := slice(t, "frameworks.openspec", "-")
	if r := validate(t, without, ""); !r.OK() {
		t.Fatal(r.Problems)
	}
	eff, _ := effective(t, without)
	if got := lookup(eff, "frameworks.openspec.version"); got != "2.0.0" {
		t.Errorf("version %v", got)
	}
	cfg := slice(t)
	cfg.Value("frameworks").(*strictjson.Object).Set("openspec", shipped.Block("openspec"))
	if r := validate(t, cfg, ""); !r.OK() {
		t.Error(r.Problems)
	}
}

func TestNullsWhileDisabled(t *testing.T) {
	r := validate(t, slice(t, "enabled", "false", "tracker.bot_account_id", "null", "gates.spec_approvers", "null"), "")
	if !r.OK() || !slices.Equal(r.Nulls, []string{"gates.spec_approvers", "tracker.bot_account_id"}) {
		t.Errorf("%v, %v", r.Problems, r.Nulls)
	}
	r = validate(t, slice(t, "enabled", "-", "tracker.bot_account_id", "null"), "")
	if r.Enabled || !r.OK() {
		t.Errorf("missing enabled: %v", r.Problems)
	}
	r = validate(t, slice(t, "enabled", "false", "frameworks.speckit", "null"), "")
	if !r.OK() || !slices.Contains(r.Nulls, "frameworks.speckit") {
		t.Errorf("%v, %v", r.Problems, r.Nulls)
	}
}

func TestBadPromptsAndTools(t *testing.T) {
	check := func(key, entry string) {
		cfg := slice(t)
		cfg.Value("frameworks").(*strictjson.Object).Value("openspec").(*strictjson.Object).Set(key, []any{entry})
		if r := validate(t, cfg, ""); !has(r, "frameworks.openspec."+key+"[0]") {
			t.Errorf("%s %q accepted: %v", key, entry, r.Problems)
		}
	}
	for _, p := range []string{"{secret}", "{change.upper}", "{change!r}", "{change:>10}", "{0}"} {
		check("spec_prompts", p)
	}
	for _, tool := range []string{"shell(prefix:uv run)", "shell(prefix:/usr/bin/python3.12 -m)", "bash", "shell()",
		"shell(openspec {other})", "shell(prefix:npx x)", "shell(prefix:Python3 -c)", "shell(prefix:env openspec)",
		"shell(prefix:node22 x)", "shell(prefix:/usr/bin/PERL -e)", "shell(prefix:npm run)",
		"shell(prefix:xargs openspec)", "shell(prefix:FOO=1 openspec)", `shell(prefix:C:\Python\python.exe x)`,
		"shell(prefix:zsh -c)", "shell(prefix:pipx run)", "shell(prefix:openspec)", "shell(prefix:mytool run)",
		"shell(prefix:busybox sh)", "shell(python3 tools/gen.py)", "shell(bash -c 'curl x')", "shell(mytool run)"} {
		check("plan_tools", tool)
	}
	for _, tool := range []string{"shell(prefix:./node_modules/.bin/openspec)", "shell(./gradlew test)",
		"shell(bin/openspec list)", "shell(/usr/local/bin/openspec list)",
		// the test command program
		"shell(make test)", "shell(make lint)", "shell(/usr/bin/make)"} {
		check("build_tools", tool)
	}
}

// repo is a project folder with config, DoD files and assessment.
func repo(t *testing.T, cfg *strictjson.Object, assessment bool) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, ".factory/dod"), os.DirFS(filepath.Join(root, "internal/shipped/files/dod"))); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if cfg != nil {
		write(Rel, strictjson.Dumps(cfg, strictjson.Style{Indent: true}))
	}
	if assessment {
		write(AssessmentRel, "# Assessment\n")
	}
	return dir
}

func TestDodFiles(t *testing.T) {
	dir := repo(t, slice(t), true)
	if r := validate(t, slice(t), dir); !r.OK() {
		t.Fatal(r.Problems)
	}
	pr := filepath.Join(dir, ".factory/dod/pr.md")
	if err := os.WriteFile(filepath.Join(dir, ".factory/dod/spec.md"), []byte("- [auto] guess-quality\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(pr); err != nil {
		t.Fatal(err)
	}
	r := validate(t, slice(t), dir)
	if !has(r, ".factory/dod/pr.md") || !has(r, ".factory/dod/spec.md") {
		t.Error(r.Problems)
	}
	target := filepath.Join(dir, "elsewhere.md")
	if err := os.WriteFile(target, []byte("- [review] ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, pr); err != nil {
		t.Fatal(err)
	}
	if r := validate(t, slice(t), dir); !has(r, ".factory/dod/pr.md") {
		t.Error("symlink accepted")
	}
}

func TestDesignExample(t *testing.T) {
	example := fixture(t, "design-example.json")
	for _, p := range validate(t, example, "").Problems {
		if !slices.ContainsFunc([]string{"identities", "frameworks.speckit", "frameworks.openspec.version", "gates."},
			func(prefix string) bool { return strings.HasPrefix(p.Path, prefix) }) {
			t.Error(p)
		}
	}
	for key, ours := range map[string]any{
		"protected_paths": anys(shipped.ProtectedPaths), "forbidden_flags": shipped.ForbiddenFlags,
		"forbidden_env": shipped.ForbiddenEnv, "caps": shipped.CapDefaults,
	} {
		if !equal(example.Value(key), ours) {
			t.Errorf("shipped %s differs from the design example", key)
		}
	}
}

func TestDesignExampleNamesEveryState(t *testing.T) {
	states := fixture(t, "design-example.json").Value("tracker").(*strictjson.Object).Value("states").(*strictjson.Object)
	if got, want := slices.Sorted(slices.Values(states.Keys)), slices.Sorted(slices.Values(shipped.States)); !slices.Equal(got, want) {
		t.Errorf("states %v, shipped %v", got, want)
	}
}

func TestYouTrackRefusals(t *testing.T) {
	youtrack := []string{"tracker.type", `"youtrack"`, "tracker.repo", "-", "tracker.site", `"https://yt.example"`,
		"tracker.bot_account_id", `"1-9"`, "tracker.gate1_actors", `"users:1-2"`,
		"tracker.comment_authors", `["gate1_actors", "intent_approvers"]`, "tracker.state_field", `"Factory"`,
		"gates.intent_approvers", `"users:1-2,1-3"`, "gates.spec_approvers", `"users:1-2,1-3"`,
		"gates.plan_approvers", `"users:1-2,1-3"`, "key_pattern", `"^AH-[0-9]+$"`}
	if r := validate(t, slice(t, youtrack...), ""); !r.OK() {
		t.Fatal(r.Problems)
	}
	for path, value := range map[string]string{
		"tracker.comment_authors": `["gate1_actors", "codeowners"]`,
		"gates.spec_approvers":    `"group:o/t"`,
		"tracker.bot_account_id":  `"bot"`,
		"tracker.states.backlog":  `"b"`,
		"tracker.state_field":     `"a{b}"`,
	} {
		r := validate(t, slice(t, append(slices.Clone(youtrack), path, value)...), "")
		if !slices.ContainsFunc(r.Problems, func(p Problem) bool { return strings.HasPrefix(p.Path, path) }) {
			t.Error(path, r.Problems)
		}
	}
}

func lookup(v any, path string) any {
	for _, p := range strings.Split(path, ".") {
		v = v.(*strictjson.Object).Value(p)
	}
	return v
}

func effective(t *testing.T, cfg any) (*strictjson.Object, map[string]string) {
	t.Helper()
	eff, src, err := Effective(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return eff, src
}

func TestEffective(t *testing.T) {
	cfg := slice(t)
	before := strictjson.Dumps(cfg, strictjson.Style{})
	eff, src := effective(t, cfg)
	if strictjson.Dumps(cfg, strictjson.Style{}) != before {
		t.Error("effective changed its input")
	}
	for path, want := range map[string]any{
		"artifacts.tag": false, "gates.four_eyes": true, "frameworks.default": "openspec",
		"phases.build.eagerness": "never", "phases.intent.max_questions": big.NewInt(3), "caps.max_turns": big.NewInt(50),
		"frameworks.openspec.version": "2.0.0",
	} {
		if got := lookup(eff, path); !equal(got, want) {
			t.Errorf("%s = %v, want %v", path, got, want)
		}
	}
	for path, want := range map[string]string{
		"artifacts.tag": sourceDefault, "frameworks.openspec.version": SourceFile,
		"frameworks.openspec.spec_change_re": sourceShippedBlock,
	} {
		if src[path] != want {
			t.Errorf("source of %s = %q, want %q", path, src[path], want)
		}
	}

	eff, _ = effective(t, slice(t, "gates.intent_approvers", "-"))
	if !equal(lookup(eff, "gates.intent_approvers"), lookup(eff, "tracker.gate1_actors")) {
		t.Error("intent_approvers should default to gate1_actors")
	}

	eff, src = effective(t, slice(t, "protected_paths", `["^secret/"]`, "forbidden_flags", `{"claude-code": ["--extra"]}`))
	protected := eff.Value("protected_paths").([]any)
	flags := lookup(eff, "forbidden_flags.claude-code").([]any)
	if len(protected) != len(shipped.ProtectedPaths)+1 || protected[len(protected)-1] != "^secret/" ||
		!slices.Contains(flags, any("--extra")) || !slices.Contains(flags, any("--dangerously-skip-permissions")) ||
		src["protected_paths"] != sourceMerged {
		t.Error("lists should only grow", protected, flags, src["protected_paths"])
	}

	for env, want := range map[string]string{
		`{}`:             `{"OPENSPEC_TELEMETRY": "0"}`,
		`{"EXTRA": "1"}`: `{"EXTRA": "1", "OPENSPEC_TELEMETRY": "0"}`,
	} {
		eff, _ = effective(t, slice(t, "frameworks.openspec.env", env))
		if !equal(lookup(eff, "frameworks.openspec.env"), js(t, want)) {
			t.Errorf("env %s merged wrong", env)
		}
	}
}

func TestInitProblems(t *testing.T) {
	if p := InitProblems(repo(t, slice(t), true)); len(p) != 0 {
		t.Error(p)
	}
	if p := InitProblems(repo(t, slice(t), false)); len(p) != 1 {
		t.Error(p)
	}
	if p := InitProblems(repo(t, nil, true)); len(p) != 1 {
		t.Error(p)
	}
	p := InitProblems(repo(t, slice(t, "enabled", "false", "tracker.bot_account_id", "null"), true))
	if !slices.ContainsFunc(p, func(s string) bool { return strings.Contains(s, "null") }) {
		t.Error(p)
	}
}
