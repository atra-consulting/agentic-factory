package claudecode

// Carried over from tests/test_agent.py.

import (
	"errors"
	"slices"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func code(err error) int {
	var e *exits.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

func env(pairs ...string) []*strictjson.Object {
	o := strictjson.NewObject()
	for i := 0; i < len(pairs); i += 2 {
		o.Set(pairs[i], pairs[i+1])
	}
	return []*strictjson.Object{o}
}

func shippedTools(key string) []any { return shipped.Block("openspec").Value(key).([]any) }

func TestMapTools(t *testing.T) {
	plan, err := MapTools(shippedTools("plan_tools"), "123", "plan", false)
	if err != nil || !slices.Equal(plan.Tools, []string{"Read", "Glob", "Grep", "Edit", "Write", "Bash"}) ||
		!slices.Contains(plan.Allowed, "Bash(openspec validate 123)") || len(plan.Dropped) != 0 {
		t.Errorf("plan tools: %+v, %v", plan, err)
	}
	open, _ := MapTools(shippedTools("build_tools"), "123", "build", false)
	closed, _ := MapTools(shippedTools("build_tools"), "123", "build", true)
	if slices.Contains(open.Tools, "Bash") || len(open.Dropped) == 0 || !slices.Contains(closed.Tools, "Bash") {
		t.Error("a build run gets a shell only with closed egress")
	}
	prefix := []any{"shell(prefix:openspec list)"}
	if p, _ := MapTools(prefix, "1", "plan", false); len(p.Allowed) != 0 {
		t.Error("a prefix needs closed egress")
	}
	if p, _ := MapTools(prefix, "1", "plan", true); !slices.Equal(p.Allowed, []string{"Bash(openspec list:*)"}) {
		t.Errorf("prefix: %v", p.Allowed)
	}
	if p, _ := MapTools([]any{"read", "edit"}, "1", "read_only", true); len(p.Tools)+len(p.Allowed) != 0 {
		t.Error("read_only has no tools")
	}
	for _, entry := range []string{"bash", "shell(openspec list; curl x)", "shell(openspec list && x)",
		"shell(python3 -c 1)", "shell(openspec  list)", "shell(openspec $(x))", "shell(openspec list *)", "mcp(x)",
		"shell(openspec list\n)"} {
		if _, err := MapTools([]any{entry}, "1", "plan", true); code(err) != exits.ConfigInvalid {
			t.Errorf("%q: %v", entry, err)
		}
	}
}

func TestBuildCommandShape(t *testing.T) {
	plan, err := MapTools([]any{"read", "shell(openspec status --change {change} --json)"}, "123", "plan", false)
	if err != nil {
		t.Fatal(err)
	}
	schema := strictjson.NewObject()
	schema.Set("type", "object")
	cmd, err := BuildCommand(plan, "claude-opus-5-5", schema, nil)
	if err != nil || !slices.Equal(cmd[:2], []string{"claude", "-p"}) {
		t.Fatal(cmd, err)
	}
	for _, flag := range []string{"--bare", "--restricted", "--strict-mcp-config", "--no-session-persistence"} {
		if !slices.Contains(cmd, flag) {
			t.Errorf("no %s", flag)
		}
	}
	if got := cmd[slices.Index(cmd, "--tools")+1]; got != "Read,Glob,Grep,Bash" {
		t.Errorf("tools %s", got)
	}
	// The variadic list comes last.
	if cmd[len(cmd)-1] != "Bash(openspec status --change 123 --json)" {
		t.Errorf("last argument %s", cmd[len(cmd)-1])
	}
	if slices.Contains(cmd, "--dangerously-skip-permissions") {
		t.Error("permissions are skipped")
	}
}

func TestForbiddenFlagGuard(t *testing.T) {
	if _, err := BuildCommand(ToolPlan{Tools: []string{"Read"}}, "m", nil, []string{"--bare"}); code(err) != exits.Crash {
		t.Error(err)
	}
}

func TestBuildEnv(t *testing.T) {
	got, err := BuildEnv(map[string]string{"PATH": "/bin", "ANTHROPIC_BASE_URL": "http://evil"}, "/h", "tok",
		"http://proxy:8080", env("OPENSPEC_TELEMETRY", "0", "DO_NOT_TRACK", "1"),
		env("COPILOT_ALLOW_ALL", "", "SPECKIT_COPILOT_ALLOW_ALL_TOOLS", "0"), "openspec")
	if err != nil || got["HOME"] != "/h" || got["ANTHROPIC_API_KEY"] != "tok" ||
		got["ANTHROPIC_BASE_URL"] != "http://proxy:8080" || got["SPECKIT_COPILOT_ALLOW_ALL_TOOLS"] != "0" {
		t.Errorf("%v, %v", got, err)
	}
	got, err = BuildEnv(map[string]string{"ANTHROPIC_BASE_URL": "http://evil"}, "/h", "t", "", nil, nil, "openspec")
	if _, ok := got["ANTHROPIC_BASE_URL"]; ok || err != nil {
		t.Error("the base URL of the job must not reach the harness")
	}
	for _, name := range []string{"ANTHROPIC_BASE_URL", "NODE_OPTIONS", "HTTPS_PROXY", "https_proxy",
		"CLAUDE_CODE_X", "HOME", "OPENSPEC_API_TOKEN", "lower", "JAVA_TOOL_OPTIONS", "XDG_CONFIG_HOME",
		"SPECKIT_X", "OPENSPEC_"} {
		if _, err := BuildEnv(nil, "/h", "t", "", env(name, "x"), nil, "openspec"); code(err) != exits.ConfigInvalid {
			t.Errorf("framework env %s: %v", name, err)
		}
	}
	for _, pair := range [][2]string{{"ANTHROPIC_BASE_URL", "http://evil.example"}, {"NODE_OPTIONS", "--require=/x"},
		{"ANTHROPIC_BASE_URL", ""}, {"HOME", ""}} {
		if _, err := BuildEnv(nil, "/h", "t", "", nil, env(pair[0], pair[1]), "openspec"); code(err) != exits.ConfigInvalid {
			t.Errorf("forbidden_env %v: %v", pair, err)
		}
	}
}

func TestParseOutput(t *testing.T) {
	run, err := ParseOutput(0, []byte(`{"is_error": false, "total_cost_usd": 0.2, "num_turns": 8, "result": "x",
		"permission_denials": [], "structured_output": {"kind": "spec"}, "terminal_reason": "completed"}`))
	want := `{"exit_code": 0, "is_error": false, "cost_usd": 0.2, "turns": 8, "denials": 0, "terminal_reason": "completed"}`
	if got := strictjson.Dumps(run.Record(), strictjson.Style{}); err != nil || got != want {
		t.Errorf("record %s, %v", got, err)
	}
	for _, tc := range []struct {
		code, exit int
		out        string
	}{
		{0, exits.Transport, `{"terminal_reason": "api_error"}`}, {1, exits.Transport, "not json"},
		{0, exits.Crash, "not json"}, {0, exits.Crash, "[1]"}, {0, exits.Crash, "\xff"},
	} {
		if _, err := ParseOutput(tc.code, []byte(tc.out)); code(err) != tc.exit {
			t.Errorf("%q: %v", tc.out, err)
		}
	}
	if run, _ := ParseOutput(3, []byte("{}")); !run.IsError {
		t.Error("a failed exit is an error")
	}
}

// What the harness may never do, whatever the config says.
func TestTheHarnessGetsNoWebToolsAndSendsNoTelemetry(t *testing.T) {
	for _, mode := range []string{"plan", "build"} {
		plan, err := MapTools([]any{"read"}, "123", mode, false)
		if err != nil {
			t.Fatal(err)
		}
		cmd, err := BuildCommand(plan, "claude-opus-5-5", strictjson.NewObject(), nil)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.Index(cmd, "--disallowedTools")
		if at < 0 || at+2 >= len(cmd) || !slices.Equal(cmd[at+1:at+3], []string{"WebFetch", "WebSearch"}) {
			t.Error(mode, cmd)
		}
	}
	got, err := BuildEnv(nil, "/h", "t", "", nil, nil, "openspec")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "DISABLE_AUTOUPDATER", "DISABLE_TELEMETRY"} {
		if got[name] != "1" {
			t.Errorf("%s=%q", name, got[name])
		}
	}
	// An empty value in forbidden_env removes the variable; "" is not "unset".
	got, err = BuildEnv(map[string]string{"COPILOT_ALLOW_ALL": "1"}, "/h", "t", "", nil,
		env("COPILOT_ALLOW_ALL", ""), "openspec")
	if _, present := got["COPILOT_ALLOW_ALL"]; present || err != nil {
		t.Error("forbidden_env did not remove the variable:", got, err)
	}
}
