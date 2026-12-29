// Package failure is factory/failure.py, `factory publish --failure` (11.4):
// the failure job.
//
// It reads only job results and guard outputs, never agent output:
//   - FACTORY_EXITS: `job=code` pairs, comma-separated. `-` means the job was
//     skipped; an empty code means it started but did not finish.
//   - FACTORY_RUNKEY and FACTORY_PHASE: the guard's outputs. Empty when the
//     guard started no run.
//   - FACTORY_RUN: the guard's `run` value, `<run id>-<attempt>`.
//
// A terminal stop adds the label first and moves from any state (ADR-0041).
// Nothing is posted when this run already has a result marker (ADR-0042).
package failure

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/effects"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/markers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/shipped"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

const (
	skipped    = -1
	unfinished = -2
	none       = -3 // no job failed
	ignored    = 10
)

var (
	jobs     = []string{"guard", "fetch", "agent", "check", "test", "publish"}
	reasons  = map[int]string{3: "check_failed", 4: "config_invalid", 5: "transport_error", 6: "test_failed"}
	silent   = []int{0, 2, 7, ignored}
	exitCode = regexp.MustCompile(`\A(?:[0-9]{0,3}|-)\z`)
	runkeyRE = regexp.MustCompile(`\A[0-9a-f]{16}\z`)
	runRE    = regexp.MustCompile(`\A(?:[0-9]+|local)-[0-9]+\z`)
)

func parseExits(text string) (map[string]int, error) {
	out := map[string]int{}
	for _, part := range strings.Split(text, ",") {
		if part = pycompat.Strip(part); part == "" {
			continue
		}
		job, code, found := strings.Cut(part, "=")
		if _, seen := out[job]; !found || !slices.Contains(jobs, job) || seen || !exitCode.MatchString(code) {
			return nil, exits.Fail(exits.Crash, "FACTORY_EXITS: bad entry %s", pycompat.Repr(part))
		}
		switch code {
		case "-":
			out[job] = skipped
		case "":
			out[job] = unfinished
		default:
			out[job], _ = strconv.Atoi(code)
		}
	}
	return out, nil
}

// firstFailure is the code that ended the run, in job order. A job that did not
// finish after all earlier ones passed counts as a crash.
func firstFailure(codes map[string]int) int {
	for _, job := range jobs {
		code, listed := codes[job]
		switch {
		case !listed || code == skipped || code == 0:
		case code == unfinished:
			return exits.Crash
		case code == ignored:
			return none // the guard ignored the trigger; nothing ran
		default:
			return code
		}
	}
	return none
}

// ownResult is a result marker of runkey after the `start` marker of this run
// (ADR-0042). comments come oldest first. It returns the marker's kind, or "".
func ownResult(comments []adapters.Comment, bot, runkey, run string) string {
	if !runRE.MatchString(run) {
		return ""
	}
	result, started := "", false
	for _, c := range comments {
		if c.Author.ID == nil || *c.Author.ID != bot || c.Edited() {
			continue
		}
		m, err := markers.Extract(c.Body)
		if err != nil || m == nil || m.Fields["runkey"] != runkey {
			continue
		}
		if m.Kind == "start" && m.Fields["run"] == run {
			started, result = true, ""
		} else if started && m.IsResult() {
			result = m.Kind
		}
	}
	return result
}

// Run is one run of the failure job. Cfg is the effective config. Tracker opens
// the tracker only when something may be posted.
type Run struct {
	Cfg     *strictjson.Object
	Env     map[string]string
	Tracker func() (trackers.Tracker, error)
	Log     func(string)
}

// Do posts the stop, if there is one to post.
func (r Run) Do() error {
	if r.Cfg.Value("enabled") != true {
		r.Log("kill switch: enabled is false; nothing posted")
		return nil
	}
	key, runkey, phase := r.Env["FACTORY_KEY"], r.Env["FACTORY_RUNKEY"], r.Env["FACTORY_PHASE"]
	if _, err := trackers.CheckKey(r.Cfg, key); err != nil {
		return err
	}
	codes, err := parseExits(r.Env["FACTORY_EXITS"])
	if err != nil {
		return err
	}
	code := firstFailure(codes)
	// This job runs only after a failure or a job timeout (ADR-0048). With a run
	// key and no code that says why, a step failed outside the factory (ADR-0047).
	ran := true
	for _, c := range codes {
		ran = ran && c != ignored
	}
	if code == none && runkey != "" && ran {
		code = exits.Crash
	}
	shown := strconv.Itoa(code)
	if code == none {
		shown = "None"
	}
	if code == none || slices.Contains(silent, code) {
		r.Log("nothing to post (exit " + shown + ")")
		return nil
	}
	if runkey == "" {
		r.Log("exit " + shown + ", but the guard started no run; nothing posted")
		return nil
	}
	if !runkeyRE.MatchString(runkey) || !slices.Contains(shipped.Phases, phase) {
		return exits.Fail(exits.Crash, "FACTORY_RUNKEY or FACTORY_PHASE is malformed")
	}

	tracker, err := r.Tracker()
	if err != nil {
		return err
	}
	comments, err := tracker.ListComments(key)
	if err != nil {
		return err
	}
	bot := roles.Text(roles.Section(r.Cfg, "tracker"), "bot_account_id")
	if kind := ownResult(comments, bot, runkey, r.Env["FACTORY_RUN"]); kind != "" {
		r.Log("run key " + runkey + " already has a " + kind + " marker; nothing posted")
		return nil
	}

	reason, known := reasons[code]
	if !known {
		reason = "crash"
	}
	env := func(name, fallback string) string {
		if v, ok := r.Env[name]; ok {
			return v
		}
		return fallback
	}
	body, err := effects.CommentBody("stop", []markers.Field{{Name: "key", Value: key}, {Name: "phase", Value: phase},
		{Name: "run", Value: env("GITHUB_RUN_ID", "local") + "-" + env("GITHUB_RUN_ATTEMPT", "1")},
		{Name: "runkey", Value: runkey}, {Name: "reason", Value: reason}}, "")
	if err != nil {
		return err
	}
	if reason != "test_failed" || phase != "build" && phase != "test" {
		// A terminal stop holds whatever the current state is (ADR-0041).
		if err := effects.StopTicket(tracker, key, r.Cfg, body); err != nil {
			return err
		}
		r.Log("exit " + shown + ": posted stop (" + reason + "), moved to stopped")
		return nil
	}
	if _, err := tracker.AddComment(key, body); err != nil {
		return err
	}
	if err := effects.SetState(tracker, key, r.Cfg, "build_failed", phase); err != nil {
		if !refusal(err) {
			return err
		}
		r.Log("stop posted, but the move to build_failed was refused: " + err.Error())
	}
	r.Log("exit " + shown + ": posted stop (" + reason + "), moved to build_failed")
	return nil
}

// refusal says whether err is an answer of the move or of the tracker, which
// the posted stop outlives. Anything else is a bug: the job fails.
func refusal(err error) bool {
	var coded *exits.Error
	var tracker *trackers.ExitError
	var transport *httpclient.Error
	return errors.As(err, &coded) || errors.As(err, &tracker) || errors.As(err, &transport)
}
