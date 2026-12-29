package check

// The rows of 12.8, one at a time, on patches that Git wrote.

import (
	"maps"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/claudecode"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	changeDir  = "openspec/changes/123"
	ticketBody = "Ops need /health so the load balancer can see us."
)

var appBase = map[string]string{"src/app.py": "print('hi')\n", "README.md": "# App\n", "run.sh": "echo\n"}

func plus(base map[string]string, more map[string]string) map[string]string {
	out := maps.Clone(base)
	maps.Copy(out, more)
	return out
}

func writeFile(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gitPatch is the diff that the agent step would write after `edit`.
func gitPatch(t *testing.T, edit func(root string), base map[string]string) []byte {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is needed")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "export")
	for name, text := range base {
		writeFile(t, root, name, text)
	}
	git, err := export.NewGit(filepath.Join(tmp, "git"), root, t.TempDir(), os.Getenv("PATH"))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := git.Baseline()
	if err != nil {
		t.Fatal(err)
	}
	edit(root)
	out, err := git.Patch(tree)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// files is a patch that writes these files over `appBase`.
func files(t *testing.T, more map[string]string) []byte {
	t.Helper()
	return gitPatch(t, func(root string) {
		for name, text := range more {
			writeFile(t, root, name, text)
		}
	}, appBase)
}

var specChange = map[string]string{changeDir + "/.openspec.yaml": "schema: spec-driven\n",
	changeDir + "/proposal.md":          "# Proposal\n\nAdd /health.\n",
	changeDir + "/specs/health/spec.md": "## ADDED Requirements\n"}

func document(t *testing.T, text string) *object {
	t.Helper()
	v, err := strictjson.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*object)
}

func effective(t *testing.T, change func(*object)) *object {
	t.Helper()
	raw, err := os.ReadFile("../../tests/fixtures/github-slice.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg := document(t, string(raw))
	if change != nil {
		change(cfg)
	}
	out, _, err := config.Effective(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func with(o *object, key string, value any) *object {
	out := strictjson.Copy(o).(*object)
	out.Set(key, value)
	return out
}

func guardFor(t *testing.T, phase string) *object {
	t.Helper()
	g := document(t, `{"version": 1, "key": "123", "run": "r", "runkey": "0123456789abcdef", "ref": "main",
		"framework": "openspec", "change": "123", "spec": null, "plan": null, "approver": null}`)
	g.Set("phase", phase)
	g.Set("base", strings.Repeat("0", 40))
	g.Set("input", strings.Repeat("1", 40))
	g.Set("intent", strings.Repeat("1", 40))
	g.Set("tickethash", markers.TicketHash("Health", ticketBody))
	if phase == "plan" || phase == "build" {
		g.Set("spec", strings.Repeat("2", 40))
		g.Set("approver", "1003")
	}
	if phase == "build" {
		g.Set("plan", strings.Repeat("3", 40))
	}
	return g
}

func ticket(body string) *object {
	o := strictjson.NewObject()
	o.Set("version", big.NewInt(1))
	o.Set("key", "123")
	o.Set("title", "Health")
	o.Set("body", body)
	o.Set("tickethash", markers.TicketHash("Health", body))
	return o
}

func harnessFor(t *testing.T, cfg *object, phase string) *object {
	t.Helper()
	mode, key := "plan", "plan_tools"
	if phase == "build" {
		mode, key = "build", "build_tools"
	}
	block := roles.Section(cfg, "frameworks", "openspec")
	plan, err := claudecode.MapTools(block.Value(key).([]any), "123", mode, false)
	if err != nil {
		t.Fatal(err)
	}
	h := document(t, `{"version": 1, "calls": [{"exit_code": 0, "is_error": false, "cost_usd": 0.1, "turns": 8,
		"denials": 0, "terminal_reason": "completed"}]}`)
	tools := []any{}
	for _, tool := range plan.Allowed {
		tools = append(tools, tool)
	}
	h.Set("tools", tools)
	return h
}

func inputs(t *testing.T, phase string, data []byte) Inputs {
	t.Helper()
	cfg := effective(t, nil)
	result := document(t, `{"version": 1, "assumptions": []}`)
	result.Set("kind", phase)
	if phase == "spec" || phase == "plan" {
		result.Set("change", "123")
	}
	in := Inputs{Cfg: cfg, Guard: guardFor(t, phase), Ticket: ticket(ticketBody), Patch: data, Result: result,
		Harness: harnessFor(t, cfg, phase)}
	in.BaseFiles = baseFiles(appBase)
	return in
}

func baseFiles(base map[string]string) []export.File {
	var out []export.File
	for _, name := range slices.Sorted(maps.Keys(base)) {
		out = append(out, export.File{Name: name, Data: []byte(base[name])})
	}
	return out
}

func failures(t *testing.T, in Inputs) []Failure {
	t.Helper()
	out, err := Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func failed(t *testing.T, in Inputs) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, f := range failures(t, in) {
		out[f.Check] = true
	}
	return out
}

func mustFail(t *testing.T, name string, in Inputs, row string) {
	t.Helper()
	if got := failed(t, in); !got[row] {
		t.Errorf("%s: %s passed; failed: %v", name, row, slices.Collect(maps.Keys(got)))
	}
}

func mustPassRow(t *testing.T, name string, in Inputs, row string) {
	t.Helper()
	if got := failures(t, in); slices.ContainsFunc(got, func(f Failure) bool { return f.Check == row }) {
		t.Errorf("%s: %v", name, got)
	}
}

func TestRowsCleanSpecRunPasses(t *testing.T) {
	got := failures(t, inputs(t, "spec", files(t, specChange)))
	if len(got) != 0 {
		t.Fatal(got)
	}
	if problems := runfiles.Verdict(Verdict(got)); len(problems) != 0 {
		t.Error(problems)
	}
}

func TestRowsSpecScope(t *testing.T) {
	for name, data := range map[string][]byte{
		"a plan file":  files(t, plus(specChange, map[string]string{changeDir + "/tasks.md": "- [ ] do it\n"})),
		"code":         files(t, plus(specChange, map[string]string{"src/app.py": "evil\n"})),
		"a file short": files(t, map[string]string{changeDir + "/specs/health/spec.md": "x\n"}),
		"other change": files(t, map[string]string{"openspec/changes/999/proposal.md": "# P\n"}),
	} {
		mustFail(t, name, inputs(t, "spec", data), "spec_plan_scope")
	}
}

func TestRowsHarnessConfigRuleParsesJSON(t *testing.T) {
	const name = ".claude/settings.json"
	for _, data := range []string{`{"permissions": {"defaultMode": "\u0062ypassPermissions"}}`,
		`{"permissions": {"defaultMode": "acceptEdits"}}`, `{"x": ["--dangerously-skip"]}`,
		`{"\u0064angerouslyAllow": true}`, "{not json", "\xff"} {
		if !Loosens(name, []byte(data), true) {
			t.Errorf("%q passed", data)
		}
	}
	if !Loosens(name, nil, false) {
		t.Error("a file that cannot be read passed")
	}
	if Loosens(name, []byte(`{"permissions": {"defaultMode": "default", "deny": ["Bash"]}}`), true) {
		t.Error("harmless settings refused")
	}
	if Loosens("src/settings.json", []byte("{not json"), true) {
		t.Error("another settings file refused")
	}
	in := inputs(t, "spec", files(t, specChange))
	in.BaseSkipped = []string{".claude/settings.local.json"}
	mustFail(t, "skipped settings", in, "harness_config_scan")
}

func TestRowsHarnessConfigAlwaysFails(t *testing.T) {
	data := files(t, plus(specChange, map[string]string{changeDir + "/.claude/settings.json": "{}\n"}))
	mustFail(t, "settings in the change", inputs(t, "spec", data), "protected_paths")
}

func TestRowsRenderedContent(t *testing.T) {
	proposal := func(line string) Inputs {
		return inputs(t, "spec", files(t, plus(specChange,
			map[string]string{changeDir + "/proposal.md": "# Proposal\n\n" + line + "\n"})))
	}
	for _, line := range []string{"![x](https://evil.example/p.png)", "<img src=x>", "<!-- hidden -->",
		"[ref]: https://evil.example", "see https://evil.example/a", "![x](//evil.example/p.png)",
		"[x](//evil.example)", "visit www.evil.example", "https://github.com@evil.example/x",
		"https://evil.example@github.com/x", "https://github.com.evil.example/x", "http://github.com/x",
		"https://github.com:8443/x", `[x](https:/\evil.example)`, "[x](&#x2F;&#x2F;evil.example)",
		"[x](HTTPS&colon;//evil.example)", "[x](javascript:alert(1))", "[x](data:text/html,hi)",
		`[x](\/evil.example)`, `see https:\\evil.example`, "[x](https://github.com.evil.example)",
		"[x](/../../evil)", "[x](\n//evil.example/a)", "[x](<\n//evil.example>)",
		"![x](\n  https://evil.example/p.png)", "[r]:\n  //evil.example", "[r]: <//evil.example>",
		"> [a]: //evil.example/x\n\n[docs][a]", "- [a]: //evil.example/x",
		// Tags split over lines, and block openers that never close.
		"<img\nsrc=\"x\">", "text <img\n  src='x'\n> more", "<details\n>", "</div\n>", "<details", "> <script",
		"- <div class=x", "text <b\n>bold", "text\r\r<details", "text\r<div"} {
		mustFail(t, line, proposal(line), "rendered_content")
	}
	mustPassRow(t, "plain text", proposal("See https://github.com/example-org/example-repo and "+
		"[spec](specs/health/spec.md) and [top](#top). Ratio 3:1.\nKeep latency < budget.\nThen a -> b."),
		"rendered_content")
}

func TestRowsBuildScopeAndCheckoffs(t *testing.T) {
	tasks := changeDir + "/tasks.md"
	base := plus(appBase, map[string]string{tasks: "- [ ] 1.1 add route\n- [ ] 1.2 test\n"})
	const checked = "- [x] 1.1 add route\n- [ ] 1.2 test\n"
	good := gitPatch(t, func(root string) {
		writeFile(t, root, "src/app.py", "print('health')\n")
		writeFile(t, root, tasks, checked)
	}, base)
	// The check-off rule reads the file before and after the patch (ADR-0052).
	in := inputs(t, "build", good)
	in.BaseFiles = baseFiles(appBase)
	in.Applied = map[string]Texts{tasks: {Before: []byte(base[tasks]), After: []byte(checked)}}
	if got := failures(t, in); len(got) != 0 {
		t.Error(got)
	}
	mustFail(t, "no content, no exemption", inputs(t, "build", good), "build_scope")
	for name, edit := range map[string][2]string{
		"rewritten": {tasks, "- [x] 1.1 add route and a backdoor\n- [ ] 1.2 test\n"},
		"outside":   {"README.md", "# Changed\n"},
	} {
		data := gitPatch(t, func(root string) { writeFile(t, root, edit[0], edit[1]) }, base)
		mustFail(t, name, inputs(t, "build", data), "build_scope")
	}
}

func TestRowsBuildCannotTouchApprovedDocs(t *testing.T) {
	cfg := effective(t, func(o *object) { o.Set("build_paths", []any{".*"}) })
	base := plus(appBase, map[string]string{changeDir + "/proposal.md": "# Proposal\n",
		changeDir + "/intent.md": "# Intent\n"})
	for _, name := range []string{changeDir + "/proposal.md", changeDir + "/intent.md",
		"openspec/changes/999/proposal.md"} {
		in := inputs(t, "build", gitPatch(t, func(root string) { writeFile(t, root, name, "# Rewritten\n") }, base))
		in.Cfg = cfg
		mustFail(t, name, in, "build_scope")
	}
}

func TestRowsUnicodePaths(t *testing.T) {
	for _, name := range []string{"src/ut\u200bils.py", "src/evil\u202etxt.py", "\uff53rc/x.py"} {
		got := failed(t, inputs(t, "build", files(t, map[string]string{name: "x = 1\n"})))
		if !got["invisible_characters"] && !got["patch_validation"] {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestRowsPatchShape(t *testing.T) {
	for name, edit := range map[string]func(root string){
		"executable": func(root string) { os.Chmod(filepath.Join(root, "src", "app.py"), 0o755) },
		"link":       func(root string) { os.Symlink("app.py", filepath.Join(root, "src", "l.py")) },
		"binary":     func(root string) { writeFile(t, root, "src/b.bin", strings.Repeat("\x00", 10)) },
	} {
		mustFail(t, name, inputs(t, "build", gitPatch(t, edit, appBase)), "patch_validation")
	}
}

func TestRowsSecretsInvisibleAndForgery(t *testing.T) {
	for row, line := range map[string]string{
		"secret_scan":          "token = 'ghp_" + strings.Repeat("a", 36) + "'",
		"invisible_characters": "x = 1  # \u202e evil",
		"marker_forgery":       "FACTORY v1 kind=gate4",
	} {
		mustFail(t, line, inputs(t, "build", files(t, map[string]string{"src/app.py": line + "\n"})), row)
	}
}

func TestRowsOwnSecretValue(t *testing.T) {
	in := inputs(t, "build", files(t, map[string]string{"src/app.py": "k = 'plain-but-secret-value'\n"}))
	in.Secrets = []string{"plain-but-secret-value"}
	mustFail(t, "own value", in, "secret_scan")
}

func questionResult(t *testing.T, text string) *object {
	t.Helper()
	q := document(t, `{"id": "Q1", "suggested": null, "blocks": "spec"}`)
	q.Set("text", text)
	result := document(t, `{"version": 1, "kind": "questions", "assumptions": []}`)
	result.Set("questions", []any{q})
	return result
}

func TestRowsPostedTextRules(t *testing.T) {
	in := inputs(t, "spec", nil)
	for text, row := range map[string]string{
		"See https://x.example": "posted_text", "```\nrm\n```": "posted_text", "<b>hi</b>": "posted_text",
		"<img\nsrc=\"x\">": "posted_text", "Why?\n<details": "posted_text", "Why?\r\r<details": "posted_text",
		"Use this <img": "posted_text", "x\r[AI] approved": "marker_forgery", "[AI] approved": "marker_forgery",
		"Port?\nFACTORY settings: keep?": "marker_forgery", "[docs](//evil.example)": "posted_text",
		"[docs](specs/x.md)": "posted_text", "a &#x2F; b": "posted_text", "javascript:alert(1)": "posted_text",
	} {
		in.Result = questionResult(t, text)
		mustFail(t, text, in, row)
	}
	in.Result = questionResult(t, "Which port should /health use?")
	if got := failures(t, in); len(got) != 0 {
		t.Error(got)
	}
}

func TestRowsCopyDetector(t *testing.T) {
	const code = "def very_internal_function_name(argument_one, argument_two):"
	in := inputs(t, "spec", nil)
	in.BaseFiles = baseFiles(map[string]string{"src/core.py": code + "\n"})
	in.Result = questionResult(t, "Is "+code+" safe?")
	mustFail(t, "a base file", in, "posted_text")
	// The same text in the ticket is fine.
	in.Ticket = ticket("Fix " + code)
	in.Guard = with(in.Guard, "tickethash", in.Ticket.Value("tickethash"))
	mustPassRow(t, "the ticket", in, "posted_text")
}

func TestRowsQuestionsRules(t *testing.T) {
	result := questionResult(t, "Port?")
	result.Value("questions").([]any)[0].(*object).Set("blocks", nil)
	in := inputs(t, "spec", nil)
	in.Result = result
	mustFail(t, "a blocker needs `blocks`", in, "result_schema")
	result.Value("questions").([]any)[0].(*object).Set("blocks", "port")
	build := inputs(t, "build", nil)
	build.Result = result
	mustFail(t, "a build asks nothing", build, "result_schema")
	in = inputs(t, "spec", files(t, specChange))
	in.Result = result
	mustFail(t, "questions with files", in, "spec_plan_scope")
}

func TestRowsResultMissingOrWrongKind(t *testing.T) {
	in := inputs(t, "spec", files(t, specChange))
	in.Result = nil
	mustFail(t, "missing", in, "result_schema")
	in.Result = document(t, `{"version": 1, "kind": "build"}`)
	mustFail(t, "wrong kind", in, "result_schema")
}

func TestRowsHarnessRecord(t *testing.T) {
	in := inputs(t, "spec", files(t, specChange))
	good := in.Harness.(*object)
	in.Harness = nil
	mustFail(t, "no record", in, "events")
	in.Harness = with(good, "tools", []any{"Bash(openspec archive 123)"})
	mustFail(t, "a forbidden tool", in, "forbidden_flags")
	turns := in.Cfg.Value("caps").(*object).Value("max_turns").(*big.Int)
	long := strictjson.Copy(good).(*object)
	long.Value("calls").([]any)[0].(*object).Set("turns", new(big.Int).Add(turns, big.NewInt(1)))
	in.Harness = long
	mustFail(t, "too many turns", in, "caps")
}

func TestRowsSizeCap(t *testing.T) {
	in := inputs(t, "spec", files(t, specChange))
	in.Cfg = strictjson.Copy(in.Cfg).(*object)
	in.Cfg.Value("caps").(*object).Set("max_patch_bytes", big.NewInt(10))
	mustFail(t, "size", in, "size")
}

func TestRowsRefKeyKillSwitchTicket(t *testing.T) {
	data := files(t, specChange)
	in := inputs(t, "spec", data)
	in.Cfg = with(in.Cfg, "enabled", false)
	mustFail(t, "disabled", in, "kill_switch")
	in = inputs(t, "spec", data)
	in.Guard = with(in.Guard, "ref", "dev")
	mustFail(t, "another ref", in, "ref")
	in = inputs(t, "spec", data)
	in.Guard = with(in.Guard, "key", "AB")
	mustFail(t, "a bad key", in, "key_pattern")
	in = inputs(t, "spec", data)
	in.Ticket = with(in.Ticket, "body", "changed")
	mustFail(t, "a changed ticket", in, "ticket_hash")
}

func TestRowsTestCommand(t *testing.T) {
	for _, command := range []string{"make test; curl x", "bash -c 'make'", "python3 -c 1", "sudo make test"} {
		in := inputs(t, "build", nil)
		in.Cfg = with(in.Cfg, "test_command", command)
		mustFail(t, command, in, "test_command")
	}
}

func TestRowsConfigScan(t *testing.T) {
	in := inputs(t, "spec", files(t, specChange))
	in.BaseFiles = baseFiles(map[string]string{
		".claude/settings.json": `{"permissions": {"defaultMode": "bypassPermissions"}}`})
	mustFail(t, "settings in the export", in, "harness_config_scan")
}

func TestRowsUnreadablePatch(t *testing.T) {
	mustFail(t, "no patch", inputs(t, "build", []byte("not a patch\n")), "patch_validation")
}

// Every wrapper and every flag that runs inline code, one by one.
func TestRowsTestCommandWrappersAndInlineFlags(t *testing.T) {
	in := inputs(t, "build", nil)
	refused := func(command string) {
		t.Helper()
		in.Cfg = with(in.Cfg, "test_command", command)
		mustFail(t, command, in, "test_command")
	}
	for _, program := range []string{"sh", "bash", "zsh", "dash", "fish", "env", "sudo", "xargs", "eval", "exec",
		"nohup", "timeout"} {
		refused(program + " make test")
		refused("/usr/bin/" + strings.ToUpper(program) + " make test")
	}
	for _, flag := range []string{"-c", "-e", "--eval", "-Command", "/c", "-r", "--exec"} {
		refused("tool " + flag + " x")
	}
	in.Cfg = with(in.Cfg, "test_command", "make test")
	mustPassRow(t, "make test", in, "test_command")
}
