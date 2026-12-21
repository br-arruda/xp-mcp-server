//go:build unix

package lock

import (
	"errors"
	"os"
	"syscall"
)

func take(file *os.File, mode Mode, wait bool) error {
	how := syscall.LOCK_EX
	if mode == Shared {
		how = syscall.LOCK_SH
	}
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err := syscall.Flock(int(file.Fd()), how)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrHeld
		}
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
