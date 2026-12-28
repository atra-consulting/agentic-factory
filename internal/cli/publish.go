package cli

// The cloud jobs `check`, `run-tests`, `publish` and `publish --failure`, as
// their commands in factory/cli.py.

import (
	"fmt"
	"os"
	"path/filepath"

	checks "github.com/atra-consulting/ksilz-atra-agent-factory/internal/check"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	failures "github.com/atra-consulting/ksilz-atra-agent-factory/internal/failure"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/publish"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runtests"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/snapshot"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

// check runs the deterministic checks and writes out/verdict.json.
func (j *job) check() (int, error) {
	raw, code, err := j.start()
	if code != 0 || err != nil {
		return code, err
	}
	if err := j.checkEnv("check"); err != nil {
		return 0, err
	}
	cfg, err := j.effective(raw)
	if err != nil {
		return 0, err
	}
	failures, err := checks.Step(cfg, j.workdir, j.envOr("PATH", "/bin:/usr/bin"))
	if err != nil {
		return 0, err
	}
	outdir := filepath.Join(j.workdir, "out")
	if err := os.MkdirAll(outdir, 0o777); err != nil {
		return 0, err
	}
	if err := writeJSON(filepath.Join(outdir, "verdict.json"), checks.Verdict(failures)); err != nil {
		return 0, err
	}
	for _, f := range failures[:min(20, len(failures))] {
		fmt.Fprintln(j.stderr, pycompat.Printable("factory check: "+f.Check+": "+f.Detail))
	}
	if len(failures) > 0 {
		return exitCheckFailed, nil
	}
	return 0, nil
}

// prepare is the start of a job with a work folder: the init gate, the config,
// the environment and a valid config, in that order.
func (j *job) prepare(name string) (*strictjson.Object, int, error) {
	raw, code, err := j.start()
	if code != 0 || err != nil {
		return nil, code, err
	}
	if err := j.checkEnv(name); err != nil {
		return nil, 0, err
	}
	cfg, err := j.effective(raw)
	return cfg, 0, err
}

func (j *job) log(prefix string) func(string) {
	return func(line string) { fmt.Fprintln(j.stderr, prefix+": "+line) }
}

// printableLog is log for lines that can name a repo path (ADR-0056).
func (j *job) printableLog(prefix string) func(string) {
	log := j.log(prefix)
	return func(line string) { log(pycompat.Printable(line)) }
}

func (j *job) runTests(trial bool) (int, error) {
	cfg, code, err := j.prepare("test")
	if code != 0 || err != nil {
		return code, err
	}
	return runtests.Run{Cfg: cfg, Repo: j.repo, Workdir: j.workdir, Env: j.env, Trial: trial,
		Log: j.log("factory run-tests")}.Do()
}

func (j *job) publish() (int, error) {
	cfg, code, err := j.prepare("publish")
	if code != 0 || err != nil {
		return code, err
	}
	return 0, publish.Run{Cfg: cfg, Repo: j.repo, Workdir: j.workdir, Env: j.env,
		Sources: func() (snapshot.Sources, error) { return j.sources(cfg) }, Log: j.printableLog("factory publish")}.Do()
}

func (j *job) failureJob() (int, error) {
	raw, code, err := j.start()
	if code != 0 || err != nil {
		return code, err
	}
	if err := j.checkEnv("failure"); err != nil {
		return 0, err
	}
	// Not validated: a config that no longer passes must still be able to stop.
	cfg, _, err := config.Effective(raw)
	if err != nil {
		return 0, err
	}
	return 0, failures.Run{Cfg: cfg, Env: j.env, Log: j.log("factory publish --failure"),
		Tracker: func() (trackers.Tracker, error) {
			tracker, _, err := trackers.Make(cfg, j.env["FACTORY_TRACKER_TOKEN"], j.options.Transport, nil)
			return tracker, err
		}}.Do()
}
