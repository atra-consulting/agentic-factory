package cli

import (
	"os"
	"syscall"
	"unsafe"
)

// isTerminal is os.isatty: the file answers the terminal call. A character
// device such as /dev/null does not.
func isTerminal(f *os.File) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGETA, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}
