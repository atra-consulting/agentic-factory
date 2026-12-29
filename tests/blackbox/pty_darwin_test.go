package blackbox

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

// openPTY returns both ends of a pseudo terminal, with the standard library.
func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	name := make([]byte, 128)
	for _, req := range []struct {
		code uintptr
		arg  uintptr
	}{{syscall.TIOCPTYGRANT, 0}, {syscall.TIOCPTYUNLK, 0}, {syscall.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))}} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), req.code, req.arg); errno != 0 {
			master.Close()
			return nil, nil, errno
		}
	}
	end := bytes.IndexByte(name, 0)
	slave, err = os.OpenFile(string(name[:end]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}
