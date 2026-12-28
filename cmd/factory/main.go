// Command factory is the Go core of the agent factory (ADR-0035). The Python
// core is the reference. The command line is in internal/cli.
package main

import (
	"os"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Environ(), os.Stdout, os.Stderr, cli.Options{Stdin: os.Stdin}))
}
