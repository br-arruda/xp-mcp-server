//go:build !windows

// Package spikeos holds the stand-ins that let the suite build for Windows in the spike of the port. It is not a
// proposal of how the port is written.
package spikeos

import (
	"os"
	"os/exec"
	"syscall"
)

const (
	LockSH = syscall.LOCK_SH
	LockEX = syscall.LOCK_EX
	LockNB = syscall.LOCK_NB
)

var (
	ErrWouldBlock  error = syscall.EWOULDBLOCK
	ErrInterrupted error = syscall.EINTR
)

func Flock(file *os.File, how int) error { return syscall.Flock(int(file.Fd()), how) }

func OpenFolderToLock(path string) (*os.File, error) { return os.Open(path) }

func InItsOwnGroup(cmd *exec.Cmd, gently bool) {
	signal := syscall.SIGKILL
	if gently {
		signal = syscall.SIGTERM
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, signal) }
}

func KillGroup(cmd *exec.Cmd) { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

func InAGroupOfTheTest(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func KillGroupOfTheTest(cmd *exec.Cmd, interrupt bool) error {
	if interrupt {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

func KillAlone(cmd *exec.Cmd) error { return syscall.Kill(cmd.Process.Pid, syscall.SIGKILL) }

func Mkfifo(path string) error { return syscall.Mkfifo(path, 0o600) }

func KeepOpenIn(cmd *exec.Cmd, file *os.File) { cmd.ExtraFiles = []*os.File{file} }
