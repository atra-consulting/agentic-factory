//go:build !linux && !darwin

package cli

import "os"

// isTerminal: elsewhere `init` asks nothing, and says that it needs a terminal.
func isTerminal(*os.File) bool { return false }
