// Package cli is the command line of the Go core (ADR-0035). The Python core is
// the reference. So far ported: `config show`, `config validate`, `guard`,
// `fetch`, `agent`, `proxy`, `check`, `run-tests`, `publish`, `publish
// --failure` and the init gate of the commands that are not built.
package cli

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/envcheck"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

const version = "0.1.0.dev0"

// Exit codes of design 11.4. "other" is also used for commands not built yet.
const (
	exitCrash          = 1
	exitCheckFailed    = 3
	exitTransport      = 5
	exitConfigInvalid  = 4
	exitInitIncomplete = 7
)

// notBuilt lists the commands the Python core has not built either. The value
// says whether they need a completed init (13.8).
var notBuilt = map[string]bool{
	"publish --local": true, "answer": true, "assess": true, "refine": true, "intent": true, "spec": true,
	"plan": true, "build": true, "test": true, "config set": false, "config framework add": false,
	"config framework status": false,
}

// Options are what a caller may replace. The release program replaces nothing.
type Options struct {
	Transport httpclient.Transport // nil: the real network
	// ModelUpstream is where `proxy` forwards. Empty: the model API. Only the
	// test probe sets it.
	ModelUpstream string
	// Stdin is where `init` asks. nil: there is no terminal.
	Stdin *os.File
}

// Run runs one command and returns its exit code. environ holds NAME=value
// lines, as os.Environ gives them.
func Run(args, environ []string, stdout, stderr io.Writer, o Options) (code int) {
	// A panic would end the process with exit 2, which means "refused". The
	// failure job posts nothing for that, so a crash must be exit 1.
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(stderr, "factory: crash: %s\n%s", pycompat.Printable(fmt.Sprint(r)), debug.Stack())
			code = exitCrash
		}
	}()
	p, code, ok := parse(args, stdout, stderr)
	if !ok {
		return code
	}
	repo := "."
	if p.has("repo") && p.flags["repo"] != "" {
		repo = p.flags["repo"]
	}
	name := strings.Join(p.path, " ")
	j := job{repo: repo, env: envcheck.Map(environ), workdir: p.flags["workdir"], stderr: stderr, options: o}

	var err error
	switch name {
	case "guard":
		code, err = j.guard()
	case "fetch":
		code, err = j.fetch()
	case "check":
		code, err = j.check()
	case "run-tests":
		code, err = j.runTests(p.has("trial"))
	case "agent":
		code, err = j.agent()
	case "proxy":
		listen, given := p.flags["listen"]
		if !given {
			listen = "0.0.0.0:8080"
		}
		code, err = j.proxy(listen)
	case "publish":
		switch {
		case p.has("failure"):
			code, err = j.failureJob()
		case p.has("local"):
			code, err = j.later("publish --local")
		default:
			code, err = j.publish()
		}
	case "init":
		code, err = setup(func() (int, error) { return j.init(p, stdout) })
	case "doctor":
		code, err = setup(func() (int, error) { return j.doctor(stdout) })
	case "config validate":
		code, err = configValidate(repo, p.has("json"), stdout)
	case "config show":
		code, err = configShow(repo, p.has("effective"), p.has("json"), stdout, stderr)
	default:
		code, err = j.later(name)
	}
	if err != nil {
		var message string
		code, message = failure(err)
		fmt.Fprintln(stderr, "factory: "+pycompat.Printable(message))
	}
	return code
}

// later answers for a command that is not built.
func (j *job) later(name string) (int, error) {
	if notBuilt[name] {
		if missing := config.InitProblems(j.repo); len(missing) > 0 {
			// 11.4: exit 7 writes one log line.
			fmt.Fprintln(j.stderr, pycompat.Printable("factory: init is not complete; run `factory init`: "+strings.Join(missing, "; ")))
			return exitInitIncomplete, nil
		}
	}
	fmt.Fprintf(j.stderr, "factory %s: not built yet in Go\n", name)
	return exitCrash, nil
}
