package cli

// `init` and `doctor`. They have no init gate: init is what completes it
// (13.8).

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"os/user"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/doctor"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/exits"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/initcmd"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

const exitRefused = 2

var applyHash = regexp.MustCompile(`\A[0-9a-f]{16}\z`)

// setup runs a command that reads a repo of any shape. A shape that Python
// fails on panics there, and here too: it becomes a crash, never a refusal.
func setup(run func() (int, error)) (code int, err error) {
	// A closed pipe gives a write error, not the end of the process. Python
	// exits with a code there too, and `init --apply` finishes its files.
	signal.Ignore(syscall.SIGPIPE)
	defer func() {
		if r := recover(); r != nil {
			code, err = exitCrash, crash(fmt.Sprintf("crash: %v", r))
		}
	}()
	code, err = run()
	// Only the two commands' own refusals keep their code.
	var coded *exits.Error
	var stop exit
	if err != nil && !errors.As(err, &coded) && !errors.As(err, &stop) {
		code, err = exitCrash, crash(err.Error())
	}
	return code, err
}

// home is the folder that holds the drafts. An empty or relative HOME would
// put them in the work folder, which may be the hostile repo.
func (j *job) home() (string, error) {
	home, set := j.env["HOME"]
	if !set {
		current, err := user.Current()
		if err != nil {
			return "", err
		}
		home = current.HomeDir
	}
	if !strings.HasPrefix(home, "/") {
		return "", exit{exitRefused, "HOME must be an absolute path"}
	}
	return pycompat.PathJoin(home), nil
}

// ask reads answers from the terminal, or is nil without one.
func (j *job) ask(stdout io.Writer) func(string) (string, error) {
	in := j.options.Stdin
	if in == nil || !isTerminal(in) {
		return nil
	}
	reader := bufio.NewReader(in)
	return func(prompt string) (string, error) {
		if _, err := io.WriteString(stdout, prompt); err != nil {
			return "", err
		}
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		// Python fails to read or to hash such a line. Never write U+FFFD for it.
		if !utf8.ValidString(line) {
			return "", errors.New("the answer is not UTF-8")
		}
		return line, nil
	}
}

func (j *job) init(p parsed, stdout io.Writer) (int, error) {
	hash, apply := p.flags["apply"], p.has("apply")
	switch {
	case p.has("review-docs"):
		return 0, invalid("--review-docs is not built yet (13.6)")
	case p.has("scan") && hash != "":
		return 0, crash("--scan and --apply do not go together")
	case apply && !applyHash.MatchString(hash):
		return 0, exit{exitRefused, "--apply takes the 16-digit hash that init printed"}
	}
	command := initcmd.Command{Repo: j.repo, Environ: j.env, Version: version, Out: stdout}
	if p.has("scan") {
		return 0, command.Scan()
	}
	var err error
	if command.Home, err = j.home(); err != nil {
		return 0, err
	}
	if apply {
		return 0, command.Apply(hash)
	}
	return 0, command.Ask(j.ask(stdout))
}

func (j *job) doctor(stdout io.Writer) (int, error) {
	return doctor.Run(j.repo, j.env, stdout)
}
