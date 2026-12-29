// Package agent is `factory agent` (6.1, 6.7, 9.1): run the harness on a
// throwaway export, as factory/agent.py. It holds only the model token.
//
// The intent run (7.7) gets no code and writes no file. It finds the intent
// section in the ticket and, if that passes, makes one read-only model call
// with no tools. Publish copies the section; the model never writes it.
package agent

import (
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/claudecode"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/dod"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envcheck"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/export"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/intake"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/prompt"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

type object = strictjson.Object

var (
	modelURLRE = regexp.MustCompile(`\Ahttps?://[a-z0-9.-]{1,253}(:[0-9]{1,5})?/?\z`)
	// The mode, prompt list and tool list of each phase that writes files.
	phaseMode = map[string][3]string{"spec": {"plan", "spec_prompts", "plan_tools"},
		"plan":  {"plan", "plan_prompts", "plan_tools"},
		"build": {"build", "build_prompts", "build_tools"}}
)

// 12.5: egress counts as open until `doctor` can prove it closed (step 10).
// So build runs get no shell tool, and other runs only exact argv entries.
const egressClosed = false

// The tests replace these: the shared time budget shows only in time.
var (
	now  = time.Now
	call = claudecode.Call
)

// Job is one run of the step.
type Job struct {
	Repo, Workdir string
	Env           map[string]string
	Log           func(string)
}

type run struct {
	Job
	cfg, block                 *object
	framework, token, modelURL string
}

func section(o *object, key string) *object {
	s, _ := o.Value(key).(*object)
	if s == nil {
		s = strictjson.NewObject()
	}
	return s
}

func text(o *object, key string) string {
	s, _ := o.Value(key).(string)
	return s
}

// stepMinutes is the step time limit. It stays far below what a duration in
// nanoseconds or seconds holds.
func stepMinutes(caps *object) int { return min(roles.Int(caps, "step_minutes"), 1_000_000) }

// flags are the flags the project forbids for the running harness.
func (r *run) flags() []string {
	var out []string
	list, _ := section(r.cfg, "forbidden_flags").Value("claude-code").([]any)
	for _, flag := range list {
		name, _ := flag.(string) // the config check allows strings only
		out = append(out, name)
	}
	return out
}

func (r *run) harnessEnv(home string) (map[string]string, string, error) {
	env, err := claudecode.BuildEnv(envcheck.ChildEnv(r.Env), home, r.token, r.modelURL,
		[]*object{section(r.block, "env")},
		[]*object{section(r.cfg, "forbidden_env"), section(r.block, "forbidden_env")}, r.framework)
	if err != nil {
		return nil, "", err
	}
	got := claudecode.Version(env)
	if want := text(section(r.cfg, "harness"), "version"); got != want {
		shown := got
		if shown == "" {
			shown = "None"
		}
		r.Log("warning: Claude Code " + shown + " differs from the pinned " + want)
	}
	return env, got, nil
}

func load(path, name string, check func(any) []string) (*object, error) {
	doc, err := strictjson.LoadFile(path)
	if err != nil {
		return nil, exits.Fail(exits.Crash, "%s: %s", name, err)
	}
	if problems := check(doc); len(problems) > 0 {
		return nil, exits.Fail(exits.Crash, "%s: %s", name, strings.Join(problems[:min(5, len(problems))], "; "))
	}
	o, _ := doc.(*object)
	return o, nil
}

func write(path string, data []byte) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, data, 0o666); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeJSON(path string, doc *object) error {
	return write(path, []byte(strictjson.Dumps(doc, strictjson.Style{Indent: true})+"\n"))
}

func (r *run) harnessDoc(got, mode string, plan claudecode.ToolPlan, calls []any) *object {
	o := strictjson.NewObject()
	o.Set("version", 1)
	o.Set("harness", "claude-code")
	var version any
	if got != "" {
		version = got
	}
	o.Set("harness_version", version)
	o.Set("tested_version", claudecode.TestedVersion)
	o.Set("mode", mode)
	o.Set("tools", append([]string{}, plan.Allowed...))
	o.Set("dropped_tools", append([]string{}, plan.Dropped...))
	o.Set("calls", calls)
	return o
}

// Run does the step. raw is the config as read; the caller has passed the init
// gate.
func Run(j Job, raw any) error {
	if problems := envcheck.Check("agent", j.Env); len(problems) > 0 {
		more := ""
		if len(problems) > 5 {
			more = "; and " + strconv.Itoa(len(problems)-5) + " more"
		}
		return exits.Fail(exits.Crash, "environment refused: %s%s",
			strings.Join(problems[:min(5, len(problems))], "; "), more)
	}
	r := &run{Job: j, token: j.Env["FACTORY_MODEL_TOKEN"], modelURL: j.Env["FACTORY_MODEL_URL"]}
	if r.token == "" {
		return exits.Fail(exits.Crash, "FACTORY_MODEL_TOKEN is not set")
	}
	if r.modelURL != "" && !modelURLRE.MatchString(r.modelURL) {
		return exits.Fail(exits.Crash, "FACTORY_MODEL_URL must be http(s)://host[:port] with no path")
	}
	report, err := config.Validate(raw, j.Repo)
	if err != nil {
		return err
	}
	if len(report.Problems) > 0 {
		return exits.Fail(exits.ConfigInvalid, "config invalid: %d problem(s)", len(report.Problems))
	}
	if r.cfg, _, err = config.Effective(raw); err != nil {
		return err
	}
	if text(section(r.cfg, "harness"), "type") != "claude-code" {
		return exits.Fail(exits.ConfigInvalid, "the first slice runs Claude Code only")
	}

	indir := filepath.Join(j.Workdir, "in")
	guard, err := load(filepath.Join(indir, "guard.json"), "in/guard.json", runfiles.Guard)
	if err != nil {
		return err
	}
	phase := text(guard, "phase")
	mode, writes := phaseMode[phase]
	if !writes && phase != "intent" {
		return exits.Fail(exits.Crash, "factory agent: the %s phase is not built yet", phase)
	}
	ticket, err := load(filepath.Join(indir, "ticket.json"), "in/ticket.json", runfiles.Ticket)
	if err != nil {
		return err
	}
	comments, err := load(filepath.Join(indir, "comments.json"), "in/comments.json", runfiles.Comments)
	if err != nil {
		return err
	}
	if text(ticket, "key") != text(guard, "key") || text(comments, "key") != text(guard, "key") ||
		text(comments, "phase") != phase {
		return exits.Fail(exits.Crash, "in/ files belong to different runs")
	}
	if text(ticket, "tickethash") != text(guard, "tickethash") {
		return exits.Fail(exits.CheckFailed, "ticket_changed: in/ticket.json differs from in/guard.json")
	}
	r.framework = text(guard, "framework")
	if _, ok := section(r.cfg, "frameworks").Value(r.framework).(*object); !ok {
		return exits.Fail(exits.Crash, "the config has no framework %s", pycompat.Repr(r.framework))
	}
	r.block = section(section(r.cfg, "frameworks"), r.framework)
	outdir := filepath.Join(j.Workdir, "out")
	if phase == "intent" {
		if err := os.MkdirAll(outdir, 0o777); err != nil {
			return err
		}
		return r.intent(outdir, ticket)
	}
	return r.files(outdir, ticket, comments, phase, text(guard, "change"), mode)
}

// files runs a phase that writes files: export, prompts, patch.
func (r *run) files(outdir string, ticket, comments *object, phase, change string, mode [3]string) error {
	entries, _ := r.block.Value(mode[2]).([]any)
	plan, err := claudecode.MapTools(entries, change, mode[0], egressClosed)
	if err != nil {
		return err
	}
	for _, entry := range plan.Dropped {
		r.Log("tool entry dropped while egress is open (12.5): " + entry)
	}
	caps := section(r.cfg, "caps")
	block, err := prompt.TicketBlock(ticket, comments, phase, roles.Int(caps, "max_ticket_chars"),
		roles.Int(caps, "max_comment_chars"))
	if err != nil {
		return err
	}
	templates, _ := r.block.Value(mode[1]).([]any)
	if len(templates) == 0 {
		return exits.Fail(exits.ConfigInvalid, "frameworks.%s.%s is empty", r.framework, mode[1])
	}

	if err := os.MkdirAll(outdir, 0o777); err != nil {
		return err
	}
	scratch, err := os.MkdirTemp(r.Workdir, "factory-agent-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	if scratch, err = filepath.Abs(scratch); err != nil {
		return err
	}
	dir, gitdir, home := filepath.Join(scratch, "export"), filepath.Join(scratch, "git"), filepath.Join(scratch, "home")
	for _, d := range []string{dir, home} {
		if err := os.Mkdir(d, 0o777); err != nil {
			return err
		}
	}
	files, err := export.Unpack(filepath.Join(r.Workdir, "in", "base.tar"), dir)
	if err != nil {
		return err
	}
	r.Log("export: " + strconv.Itoa(files) + " entries")
	pathEnv, ok := r.Env["PATH"]
	if !ok {
		pathEnv = "/bin:/usr/bin"
	}
	git, err := export.NewGit(gitdir, dir, home, pathEnv)
	if err != nil {
		return err
	}
	tree, err := git.Baseline()
	if err != nil {
		return err
	}

	env, got, err := r.harnessEnv(home)
	if err != nil {
		return err
	}
	schema := prompt.ResultSchema(phase, roles.Int(caps, "max_question_chars"))
	// All harness calls of the step share one budget (ADR-0047).
	deadline := now().Add(time.Duration(stepMinutes(caps)) * time.Minute)
	calls := []any{}
	var last claudecode.Run
	for i, t := range templates {
		final := i == len(templates)-1
		template, _ := t.(string)
		input := prompt.Render(template, block, change)
		var wanted *object
		if final {
			input += prompt.ResultInstruction(phase)
			wanted = schema
		}
		cmd, err := claudecode.BuildCommand(plan, text(section(r.cfg, "harness"), "model"), wanted, r.flags())
		if err != nil {
			return err
		}
		left := int((deadline.Sub(now()) + time.Second - 1) / time.Second) // rounded up
		if left <= 0 {
			return exits.Fail(exits.Crash, "the harness ran past the step time limit")
		}
		if last, err = call(cmd, input, dir, env, left); err != nil {
			return err
		}
		calls = append(calls, last.Record())
		r.Log("harness call " + strconv.Itoa(i+1) + "/" + strconv.Itoa(len(templates)) + ": exit " +
			strconv.Itoa(last.ExitCode) + ", " + shown(last.Turns) + " turns, " + strconv.Itoa(last.Denials) + " denials")
		if last.IsError && !final {
			break
		}
	}
	// ADR-0045: before Git reads the tree again. A refused run has no patch.
	var patch []byte
	refused := export.CheckNoGit(dir)
	if refused == nil {
		if patch, err = git.Patch(tree); err != nil {
			return err
		}
	}
	if err := writeJSON(filepath.Join(outdir, "harness.json"), r.harnessDoc(got, mode[0], plan, calls)); err != nil {
		return err
	}
	if refused != nil {
		return refused
	}
	if err := write(filepath.Join(outdir, "patch"), patch); err != nil {
		return err
	}
	if last.IsError {
		return exits.Fail(exits.CheckFailed, "the harness call failed")
	}
	result, err := prompt.ResultDoc(last.Structured, change)
	if err != nil {
		return err
	}
	return writeJSON(filepath.Join(outdir, "result.json"), result)
}

// shown writes a turn count as Python's str does.
func shown(v any) string {
	switch t := v.(type) {
	case *big.Int:
		return t.String()
	case bool:
		if t {
			return "True"
		}
		return "False"
	}
	return "None"
}

// intent is the Gate 2 run (7.7).
func (r *run) intent(outdir string, ticket *object) error {
	heading := text(section(r.cfg, "intake"), "intent_heading")
	caps := section(r.cfg, "caps")
	limit := roles.Int(caps, "max_intent_chars")
	part, reason := intake.Extract(text(ticket, "body"), heading, limit)
	calls := []any{}
	got := ""
	var result *object
	blocked := func(reasons []any, id string) *object {
		o := strictjson.NewObject()
		o.Set("version", 1)
		o.Set("kind", "assess")
		o.Set("verdict", "not_ready")
		o.Set("reasons", reasons)
		o.Set("reason_ids", []any{id})
		return o
	}
	if reason != "" {
		r.Log("intent section: " + reason)
		result = blocked([]any{intake.ReasonText(reason, heading, limit)}, reason)
	} else {
		done, failed, err := IntentAutoLines(r.Repo, part, text(r.block, "intent_file"))
		if err != nil {
			return err
		}
		if len(failed) > 0 {
			r.Log("intent definition of done: " + strings.Join(failed, "; "))
			reasons := []any{}
			for _, f := range failed[:min(10, len(failed))] {
				reasons = append(reasons, "The intent fails the definition of done, "+f+".")
			}
			result = blocked(reasons, "intent_dod_failed")
		} else if result, got, calls, err = r.review(part, done); err != nil {
			return err
		}
	}
	plan := claudecode.ToolPlan{}
	if err := writeJSON(filepath.Join(outdir, "harness.json"), r.harnessDoc(got, "read_only", plan, calls)); err != nil {
		return err
	}
	if err := write(filepath.Join(outdir, "patch"), []byte{}); err != nil {
		return err
	}
	return writeJSON(filepath.Join(outdir, "result.json"), result)
}

// review is the one model call of the intent run, in an empty folder.
func (r *run) review(part, done string) (*object, string, []any, error) {
	scratch, err := os.MkdirTemp(r.Workdir, "factory-intent-")
	if err != nil {
		return nil, "", nil, err
	}
	defer os.RemoveAll(scratch)
	if scratch, err = filepath.Abs(scratch); err != nil {
		return nil, "", nil, err
	}
	home, cwd := filepath.Join(scratch, "home"), filepath.Join(scratch, "empty")
	for _, d := range []string{home, cwd} {
		if err := os.Mkdir(d, 0o777); err != nil {
			return nil, "", nil, err
		}
	}
	env, got, err := r.harnessEnv(home)
	if err != nil {
		return nil, "", nil, err
	}
	plan, err := claudecode.MapTools(nil, "", "read_only", egressClosed)
	if err != nil {
		return nil, "", nil, err
	}
	caps := section(r.cfg, "caps")
	cmd, err := claudecode.BuildCommand(plan, text(section(r.cfg, "harness"), "model"),
		prompt.AssessSchema(roles.Int(caps, "max_question_chars")), r.flags())
	if err != nil {
		return nil, "", nil, err
	}
	call, err := claudecode.Call(cmd, prompt.IntentReview(part, done), cwd, env, stepMinutes(caps)*60)
	if err != nil {
		return nil, "", nil, err
	}
	r.Log("intent review: exit " + strconv.Itoa(call.ExitCode) + ", " + shown(call.Turns) + " turns")
	phase := section(section(r.cfg, "phases"), "intent")
	eagerness, ok := phase.Value("eagerness").(string)
	if !ok {
		eagerness = "never"
	}
	var structured any
	if !call.IsError {
		structured = call.Structured
	}
	return prompt.AssessDoc(structured, roles.Int(phase, "max_questions"), eagerness != "never"), got,
		[]any{call.Record()}, nil
}

// IntentAutoLines is the intent DoD file from the default-branch checkout, and its
// failed `[auto]` lines.
func IntentAutoLines(repo, part, intentFile string) (string, []string, error) {
	raw, err := os.ReadFile(filepath.Join(repo, ".factory", "dod", "intent.md"))
	if err == nil {
		text := universalNewlines(string(raw))
		lines, perr := dod.Parse(text)
		if perr == nil {
			files := []string{intentFile}
			slices.Sort(files)
			return text, dod.EvaluateAuto(lines, part, files), nil
		}
		err = perr
	}
	return "", nil, exits.Fail(exits.ConfigInvalid, ".factory/dod/intent.md: %s", err)
}

// universalNewlines reads line ends as Python's text mode does.
func universalNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
