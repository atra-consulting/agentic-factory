// Package claudecode is the Claude Code adapter (9.1, 9.2, ADR-0023), as
// factory/harness/claude_code.py. The exit code is recorded, never trusted
// alone: the check step decides.
package claudecode

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envrules"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	program = "claude"
	// TestedVersion is the Claude Code version the flags come from.
	TestedVersion = "2.1.353"
)

var (
	named   = map[string][]string{"read": {"Read", "Glob", "Grep"}, "edit": {"Edit"}, "write": {"Write"}}
	shellRE = regexp.MustCompile(`\Ashell\((prefix:)?(.+)\)\z`)
	// After `{change}` expands, an argv may hold only these characters. No
	// shell operators, quotes, globs or rule syntax.
	safeArgv     = regexp.MustCompile(`\A[A-Za-z0-9 ._/=-]+\z`)
	versionRE    = regexp.MustCompile(`\A[\t-\r ]*([0-9]+\.[0-9]+\.[0-9]+)`)
	alwaysDenied = []string{"WebFetch", "WebSearch"}
)

// ToolPlan is the tool list of one run.
type ToolPlan struct {
	Tools   []string // for --tools
	Allowed []string // for --allowedTools
	Dropped []string // shell entries dropped while egress is open (12.5)
}

func configError(format string, a ...any) error { return exits.Fail(exits.ConfigInvalid, format, a...) }

// MapTools maps factory entries (9.1) to Claude Code tools. It refuses what
// cannot map. A read-only run gets no tools.
func MapTools(entries []any, change, mode string, egressClosed bool) (ToolPlan, error) {
	plan := ToolPlan{Tools: []string{}, Allowed: []string{}, Dropped: []string{}}
	if mode == "read_only" {
		return plan, nil
	}
	for _, v := range entries {
		entry, _ := v.(string)
		if names, ok := named[entry]; ok {
			for _, name := range names {
				if !slices.Contains(plan.Tools, name) {
					plan.Tools = append(plan.Tools, name)
					plan.Allowed = append(plan.Allowed, name)
				}
			}
			continue
		}
		m := shellRE.FindStringSubmatch(entry)
		if m == nil {
			return plan, configError("tool entry %s has no Claude Code mapping", pycompat.Repr(entry))
		}
		prefix, argv := m[1] != "", strings.ReplaceAll(m[2], "{change}", change)
		if !safeArgv.MatchString(argv) || argv != strings.Join(pycompat.Fields(argv), " ") {
			return plan, configError("tool entry %s holds characters the adapter will not map", pycompat.Repr(entry))
		}
		words := pycompat.Fields(argv)
		if len(words) == 0 || !slices.Contains(shipped.FrameworkPrograms, words[0]) {
			return plan, configError("tool entry %s does not name a framework CLI", pycompat.Repr(entry))
		}
		// 12.5: while egress is open, build runs get no shell tool, and other
		// runs only exact argv entries.
		if !egressClosed && (mode == "build" || prefix) {
			plan.Dropped = append(plan.Dropped, entry)
			continue
		}
		rule := "Bash(" + argv + ")"
		if prefix {
			rule = "Bash(" + argv + ":*)"
		}
		plan.Allowed = append(plan.Allowed, rule)
		if !slices.Contains(plan.Tools, "Bash") {
			plan.Tools = append(plan.Tools, "Bash")
		}
	}
	return plan, nil
}

// BuildCommand is the argument list of one call. A forbidden flag in it is a
// bug of this adapter. A nil schema means none.
func BuildCommand(plan ToolPlan, model string, schema *strictjson.Object, forbidden []string) ([]string, error) {
	cmd := []string{program, "-p", "--bare", "--restricted", "--strict-mcp-config", "--no-session-persistence",
		"--output-format", "json", "--model", model, "--tools", strings.Join(plan.Tools, ",")}
	if schema != nil {
		cmd = append(cmd, "--json-schema", strictjson.Dumps(schema, strictjson.Style{ASCII: true, Tight: true}))
	}
	cmd = append(append(cmd, "--disallowedTools"), alwaysDenied...)
	if len(plan.Allowed) > 0 {
		cmd = append(append(cmd, "--allowedTools"), plan.Allowed...)
	}
	banned := []string{}
	flags, _ := shipped.ForbiddenFlags.Value("claude-code").([]any)
	for _, f := range flags {
		s, _ := f.(string)
		banned = append(banned, s)
	}
	for _, arg := range cmd {
		for _, flag := range append(banned, forbidden...) {
			name, _, _ := strings.Cut(flag, "=")
			if arg == flag || arg == name || strings.HasPrefix(arg, name+"=") {
				return nil, exits.Fail(exits.Crash, "adapter bug: forbidden flag %s in the command", flag)
			}
		}
	}
	return cmd, nil
}

// BuildEnv is the environment of the harness. base is already the child
// allowlist. frameworkEnv and forbidden are objects of name to text, or nil.
func BuildEnv(base map[string]string, home, token, modelURL string, frameworkEnv, forbidden []*strictjson.Object,
	framework string) (map[string]string, error) {
	env := map[string]string{}
	for k, v := range base {
		env[k] = v
	}
	for _, o := range frameworkEnv {
		for i := range o.Len() {
			name := o.Keys[i]
			if why := envrules.Framework(framework, name); why != "" { // config validation refuses these too
				return nil, configError("framework env %s %s", name, why)
			}
			env[name], _ = o.Value(name).(string)
		}
	}
	env["HOME"] = home               // empty: no user settings, no login (S2)
	env["ANTHROPIC_API_KEY"] = token // the real key, or the proxy placeholder (S4)
	env["CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"] = "1"
	env["DISABLE_AUTOUPDATER"] = "1"
	env["DISABLE_TELEMETRY"] = "1"
	delete(env, "ANTHROPIC_BASE_URL")
	if modelURL != "" {
		env["ANTHROPIC_BASE_URL"] = modelURL
	}
	// A later object wins, and a name keeps its first place, as Python's `|`.
	merged := strictjson.NewObject()
	for _, o := range forbidden {
		for i := range o.Len() {
			merged.Set(o.Keys[i], o.Value(o.Keys[i]))
		}
	}
	for _, name := range merged.Keys {
		must, _ := merged.Value(name).(string)
		if why := envrules.Forbidden(name, must, shipped.Frameworks); why != "" {
			return nil, configError("forbidden_env %s %s", name, why)
		}
		if must == "" {
			delete(env, name)
		} else {
			env[name] = must
		}
	}
	return env, nil
}

// Run is the outcome of one call.
type Run struct {
	ExitCode       int
	IsError        bool
	Cost           any // nil or a number
	Turns          any // nil or a whole number
	Denials        int
	Structured     any
	TerminalReason any // nil or text
}

// Record is the entry of out/harness.json: what the run did, never the model text.
func (r Run) Record() *strictjson.Object {
	o := strictjson.NewObject()
	o.Set("exit_code", r.ExitCode)
	o.Set("is_error", r.IsError)
	o.Set("cost_usd", r.Cost)
	o.Set("turns", r.Turns)
	o.Set("denials", r.Denials)
	o.Set("terminal_reason", r.TerminalReason)
	return o
}

// truthy is Python's bool().
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case *big.Int:
		return t.Sign() != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case *strictjson.Object:
		return t.Len() > 0
	}
	return true
}

// ParseOutput reads the JSON the harness printed.
func ParseOutput(code int, stdout []byte) (Run, error) {
	none := Run{}
	var value any
	err := errors.New("not UTF-8")
	if utf8.Valid(stdout) {
		value, err = strictjson.Parse(string(stdout))
	}
	if err != nil {
		status := exits.Crash
		if code != 0 {
			status = exits.Transport
		}
		return none, exits.Fail(status, "the harness printed no JSON result (exit %d)", code)
	}
	data, ok := value.(*strictjson.Object)
	if !ok {
		return none, exits.Fail(exits.Crash, "the harness result is not a JSON object")
	}
	run := Run{ExitCode: code, IsError: truthy(data.Value("is_error")) || code != 0,
		Structured: data.Value("structured_output")}
	switch v := data.Value("total_cost_usd").(type) {
	case bool, *big.Int, float64:
		run.Cost = v
	}
	switch v := data.Value("num_turns").(type) {
	case bool, *big.Int:
		run.Turns = v
	}
	if v := data.Value("permission_denials"); truthy(v) {
		switch t := v.(type) {
		case []any:
			run.Denials = len(t)
		case *strictjson.Object:
			run.Denials = t.Len()
		case string:
			run.Denials = utf8.RuneCountInString(t)
		default:
			return none, exits.Fail(exits.Crash, "the harness result has bad permission_denials")
		}
	}
	if s, ok := data.Value("terminal_reason").(string); ok {
		run.TerminalReason = s
		if s == "api_error" {
			return none, exits.Fail(exits.Transport, "model API error")
		}
	}
	return run, nil
}

// start runs the program found on the child's PATH, with only the child's
// environment. It waits until the program and every process that holds its
// output are done, then ends what is left of the process group, so nothing
// writes to the export afterwards.
func start(cmd []string, input string, dir string, env map[string]string, timeout time.Duration) ([]byte, int, error) {
	name, err := export.Look(cmd[0], env["PATH"])
	if err != nil {
		return nil, 0, err
	}
	command := exec.Command(name, cmd[1:]...)
	command.Args[0] = cmd[0]
	command.Dir = dir
	command.Env = []string{}
	for k, v := range env {
		command.Env = append(command.Env, k+"="+v)
	}
	slices.Sort(command.Env)
	command.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		return nil, 0, err
	}
	end := func() { syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err = <-done:
		end()
	case <-timer.C:
		end()
		// A process that left the group may still hold the pipes. The step
		// fails here, so nothing waits for it.
		return nil, 0, context.DeadlineExceeded
	}
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		return nil, 0, err
	}
	code := command.ProcessState.ExitCode()
	if status, ok := command.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		code = -int(status.Signal()) // as Python's returncode
	}
	return stdout.Bytes(), code, nil
}

// Version is the version the harness reports, or "".
func Version(env map[string]string) string {
	out, _, err := start([]string{program, "--version"}, "", "", env, time.Minute)
	if err != nil {
		return ""
	}
	if m := versionRE.FindSubmatch(out); m != nil {
		return string(m[1])
	}
	return ""
}

// Call runs one prompt. The prompt goes in on stdin.
func Call(cmd []string, prompt, dir string, env map[string]string, seconds int) (Run, error) {
	out, code, err := start(cmd, prompt, dir, env, time.Duration(seconds)*time.Second)
	if errors.Is(err, context.DeadlineExceeded) {
		return Run{}, exits.Fail(exits.Crash, "the harness ran longer than %d s", seconds)
	}
	if err != nil {
		return Run{}, exits.Fail(exits.Crash, "cannot start the harness: %s", err)
	}
	return ParseOutput(code, out)
}
