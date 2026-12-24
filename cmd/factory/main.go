// Command factory is the Go core of the agent factory (ADR-0035). The Python
// core is the reference. So far ported: `config show`, `config validate` and
// the init gate of the commands that are not built.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/config"
)

const version = "0.1.0.dev0"

// Exit codes of design 11.4. "other" is also used for commands not built yet.
const (
	exitCrash          = 1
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

func run(args []string, stdout, stderr io.Writer) int {
	p, code, ok := parse(args, stdout, stderr)
	if !ok {
		return code
	}
	repo := "."
	if p.has("repo") && p.flags["repo"] != "" {
		repo = p.flags["repo"]
	}
	name := strings.Join(p.path, " ")

	var err error
	switch name {
	case "config validate":
		code, err = configValidate(repo, p.has("json"), stdout)
	case "config show":
		code, err = configShow(repo, p.has("effective"), p.has("json"), stdout, stderr)
	default:
		if name == "publish" && p.has("local") {
			name += " --local"
		}
		if notBuilt[name] {
			if missing := config.InitProblems(repo); len(missing) > 0 {
				// 11.4: exit 7 writes one log line.
				fmt.Fprintln(stderr, "factory: init is not complete; run `factory init`: "+strings.Join(missing, "; "))
				return exitInitIncomplete
			}
		}
		fmt.Fprintf(stderr, "factory %s: not built yet in Go\n", name)
		return exitCrash
	}
	var stop exit
	if errors.As(err, &stop) {
		fmt.Fprintln(stderr, "factory: "+stop.message)
		return stop.code
	}
	return code
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
