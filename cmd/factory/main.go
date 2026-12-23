// Command factory is the Go core of the agent factory (ADR-0035).
// The port starts empty: only --version works. The Python core is the reference.
package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.1.0.dev0"

// exitCrash is "other" in design 11.4; the Python core also uses it for commands not built yet.
const exitCrash = 1

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintf(stdout, "factory %s\n", version)
		return 0
	}
	fmt.Fprintln(stderr, "factory: not built yet in Go")
	return exitCrash
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
