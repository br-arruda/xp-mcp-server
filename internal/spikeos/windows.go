//go:build windows

// Package spikeos holds the stand-ins that let the suite build for Windows in the spike of the port. It is not a
// proposal of how the port is written.
package spikeos

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const (
	LockSH = 1
	LockEX = 2
	LockNB = 4
)

var (
	ErrWouldBlock  = errors.New("the lock is held by another")
	ErrInterrupted = errors.New("never answered on Windows")
)

// The range is far past the end of the file, because a lock of Windows also refuses the read of the bytes it covers.
func Flock(file *os.File, how int) error {
	var flags uint32
	if how&LockEX != 0 {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	if how&LockNB != 0 {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &windows.Overlapped{OffsetHigh: 0x7fffffff})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return ErrWouldBlock
	}
	return err
}

// A file of the temporary folder stands for the folder, so that the stand-in leaves nothing among the files that the
// tests list.
func OpenFolderToLock(path string) (*os.File, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	real, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	name := fmt.Sprintf("xp-spike-lock-%x", sha256.Sum256([]byte(real)))
	return os.OpenFile(filepath.Join(os.TempDir(), name[:40]), os.O_RDWR|os.O_CREATE, 0o600)
}

func killTree(cmd *exec.Cmd) error {
	return exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(cmd.Process.Pid)).Run()
}

func InItsOwnGroup(cmd *exec.Cmd, _ bool) {
	cmd.Cancel = func() error { return killTree(cmd) }
}

func KillGroup(cmd *exec.Cmd) { _ = killTree(cmd) }

func InAGroupOfTheTest(*exec.Cmd) {}

func KillGroupOfTheTest(cmd *exec.Cmd, _ bool) error { return killTree(cmd) }

func KillAlone(cmd *exec.Cmd) error { return cmd.Process.Kill() }

func Mkfifo(string) error { return errors.New("spike: no named pipe in the file system of Windows") }

// Windows starts no program with more than its three files, so the runs that look past it give the lock to no one.
func KeepOpenIn(cmd *exec.Cmd, file *os.File) {
	if os.Getenv("XP_SPIKE_HELPERS") != "1" {
		cmd.ExtraFiles = []*os.File{file}
	}
}
