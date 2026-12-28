// Package exits is an error that carries the exit code of design 11.4.
package exits

import "fmt"

// Exit codes.
const (
	Crash         = 1
	Refused       = 2
	CheckFailed   = 3
	ConfigInvalid = 4
	Transport     = 5
)

// Error ends a command with Code and one line.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Fail returns an Error.
func Fail(code int, format string, a ...any) error {
	return &Error{code, fmt.Sprintf(format, a...)}
}
