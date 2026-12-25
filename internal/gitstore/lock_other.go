//go:build !windows

package gitstore

import (
	"errors"
	"syscall"
)

// Only a test that has xp serve a person on Windows reaches this, and it says which processes run.
func runningProcesses() ([]process, error) {
	return nil, errors.New("xp lists the processes that run only on Windows")
}

// No signal is sent with 0: the system only says whether the process is there, also when it is of another user.
func lives(process int) bool {
	err := syscall.Kill(process, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
