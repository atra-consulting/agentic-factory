// Package runtests is factory/run_tests.py, `factory run-tests [--trial]` (7.1,
// 11.4): the test job.
//
// It runs `test_command` on a fresh export of the input commit plus
// `out/patch`, at most twice for flake tolerance. No secrets, no egress (12.5):
// the workflow gives this job none. The agent never sees the result; the log
// goes to `out/test.log` for people only, never into `in/`.
package runtests

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	checks "github.com/atra-consulting/ksilz-atra-agent-factory/internal/check"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envcheck"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/runfiles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

const (
	attempts    = 2
	maxLog      = 2_000_000
	testsFailed = 6
)

// Run is one run of the test job. Cfg is valid and effective.
type Run struct {
	Cfg           *strictjson.Object
	Repo, Workdir string
	Env           map[string]string
	Trial         bool
	Log           func(string)
}

// childEnv is the child allowlist plus HOME (tool caches baked into the image)
// and CI.
func childEnv(environ map[string]string) map[string]string {
	env := envcheck.ChildEnv(environ)
	env["CI"] = "true"
	if home := environ["HOME"]; home != "" {
		env["HOME"] = home
	}
	return env
}

// look finds program as Python's Popen does: on the PATH of the child, with
// relative entries read from its folder.
func look(program, dir, pathEnv string) (string, error) {
	if strings.Contains(program, "/") {
		return program, nil
	}
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry == "" {
			entry = "."
		}
		name := filepath.Join(entry, program)
		full := name
		if !filepath.IsAbs(full) {
			full = filepath.Join(dir, name)
		}
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return filepath.Abs(full)
		}
	}
	return "", syscall.ENOENT
}

// runOnce returns the exit code. The whole process group dies on timeout.
func runOnce(argv []string, dir string, env map[string]string, timeout time.Duration,
	log *os.File) (code int, timedOut bool, err error) {
	pathEnv, set := env["PATH"]
	if !set {
		pathEnv = "/bin:/usr/bin"
	}
	var command *exec.Cmd
	program, err := look(argv[0], dir, pathEnv)
	if err == nil {
		command = &exec.Cmd{Path: program, Args: argv, Dir: dir, Env: []string{}, Stdout: log, Stderr: log,
			SysProcAttr: &syscall.SysProcAttr{Setsid: true}}
		for name, value := range env {
			command.Env = append(command.Env, name+"="+value)
		}
		slices.Sort(command.Env)
		err = command.Start()
	}
	if err != nil {
		_, err = fmt.Fprintf(log, "factory: cannot start %s: %s\n", argv[0], err)
		return 127, false, err
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err = <-done:
	case <-timer.C:
		if syscall.Kill(-command.Process.Pid, syscall.SIGKILL) != nil {
			command.Process.Kill()
		}
		<-done
		_, err = fmt.Fprintf(log, "\nfactory: timed out after %d seconds\n", int(timeout.Seconds()))
		return 0, true, err
	}
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		return 0, false, err
	}
	code = command.ProcessState.ExitCode()
	if status, ok := command.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		code = -int(status.Signal()) // as Python's returncode
	}
	return code, false, nil
}

// cut shortens a log that is larger than the cap.
func cut(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Size() <= maxLog {
		return nil
	}
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	err = file.Truncate(maxLog)
	if err == nil {
		_, err = file.Seek(0, io.SeekEnd)
	}
	if err == nil {
		_, err = file.WriteString("\nfactory: log cut at the size cap\n")
	}
	return errors.Join(err, file.Close())
}

// tries runs up to two attempts that share the step's time budget. It says
// whether one passed.
func tries(argv []string, dir string, env map[string]string, budget time.Duration, logPath string,
	log func(string)) (bool, error) {
	started := time.Now()
	for attempt := 1; attempt <= attempts; attempt++ {
		left := budget - time.Since(started)
		if left <= 0 {
			log("no time left for attempt " + strconv.Itoa(attempt))
			break
		}
		if attempt < attempts {
			left /= 2
		}
		file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
		if err != nil {
			return false, err
		}
		_, err = fmt.Fprintf(file, "factory: attempt %d: %s\n", attempt, pycompat.ShlexJoin(argv))
		code, timedOut := 0, false
		if err == nil {
			code, timedOut, err = runOnce(argv, dir, env, left, file)
		}
		if err := errors.Join(err, file.Close()); err != nil {
			return false, err
		}
		result := "exit " + strconv.Itoa(code)
		if timedOut {
			result = "timed out"
		}
		log("attempt " + strconv.Itoa(attempt) + ": " + result)
		if code == 0 && !timedOut {
			return true, nil
		}
	}
	return false, nil
}

// Do runs the tests and returns the exit code.
func (r Run) Do() (int, error) {
	cmd, ok := r.Cfg.Value("test_command").(string)
	if !ok || pycompat.Strip(cmd) == "" {
		return 0, exits.Fail(exits.ConfigInvalid, "test_command is not set")
	}
	argv, err := pycompat.ShlexSplit(cmd)
	if err != nil || len(argv) == 0 {
		return 0, exits.Fail(exits.Crash, "test_command does not split")
	}
	minutes, err := strconv.Atoi(roles.Text(roles.Section(r.Cfg, "caps"), "step_minutes"))
	if err != nil {
		return 0, exits.Fail(exits.ConfigInvalid, "caps.step_minutes is not a whole number")
	}
	budget := time.Duration(min(minutes, 1_000_000)) * time.Minute
	outdir := filepath.Join(r.Workdir, "out")
	if err := os.MkdirAll(outdir, 0o777); err != nil {
		return 0, err
	}
	logPath := filepath.Join(outdir, "test.log")
	// Unlink, not Remove: a folder in its place fails.
	if err := syscall.Unlink(logPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	env := childEnv(r.Env)
	finish := func(passed bool) (int, error) {
		if err := cut(logPath); err != nil {
			return 0, err
		}
		if passed {
			return 0, nil
		}
		return testsFailed, nil
	}

	if r.Trial {
		passed, err := tries(argv, r.Repo, env, budget, logPath, r.Log)
		if err != nil {
			return 0, err
		}
		return finish(passed)
	}

	doc, err := strictjson.LoadFile(filepath.Join(r.Workdir, "in", "guard.json"))
	if err != nil {
		return 0, exits.Fail(exits.Crash, "in/guard.json: %s", err)
	}
	if len(runfiles.Guard(doc)) > 0 {
		return 0, exits.Fail(exits.Crash, "in/guard.json is not valid")
	}
	if phase := roles.Text(doc.(*strictjson.Object), "phase"); phase != "build" && phase != "test" {
		return 0, exits.Fail(exits.Crash, "run-tests runs for build and test, not %s", phase)
	}
	patchPath := filepath.Join(outdir, "patch") // relative: fails as Python does
	info, err := os.Stat(patchPath)
	if err != nil || !info.Mode().IsRegular() {
		return 0, exits.Fail(exits.CheckFailed, "out/patch is missing")
	}
	if info.Size() == 0 {
		r.Log("empty patch (a questions result): nothing to test")
		return 0, nil
	}

	pathEnv, set := r.Env["PATH"]
	if !set {
		pathEnv = "/bin:/usr/bin"
	}
	passed, err := func() (bool, error) {
		dir, git, err := checks.Scratch(filepath.Join(r.Workdir, "in", "base.tar"), r.Workdir, "factory-test-", pathEnv)
		if dir != "" {
			defer os.RemoveAll(dir)
		}
		if err != nil {
			return false, err
		}
		if reason := git.Apply(patchPath, false); reason != "" {
			return false, exits.Fail(exits.CheckFailed, "the patch does not apply: %s", reason)
		}
		return tries(argv, filepath.Join(dir, "export"), env, budget, logPath, r.Log)
	}()
	if err != nil {
		return 0, err
	}
	return finish(passed)
}
