//go:build unix

package tree

import (
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"
)

// Run runs the command and waits for it, as its own Run does. With a limit, the command is one of
// exec.CommandContext, and all that it starts is in a group of its own, which ends together: a connection that
// hangs is of a child of git. It has no terminal, so nothing that it starts can ask the person there.
func Run(cmd *exec.Cmd, limit Limit) error {
	if limit == NoLimit {
		return cmd.Run()
	}
	signal := syscall.SIGKILL
	if limit == AskThenKill {
		signal = syscall.SIGTERM
	}
	var cut atomic.Bool
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		cut.Store(true)
		return syscall.Kill(-cmd.Process.Pid, signal)
	}
	// A connection of ssh that is kept for the next command keeps the output of git open.
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if limit == AskThenKill && cut.Load() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return err
}

// HandLock makes the lock go along with the command, so that what outlives a killed xp still keeps the next one
// waiting.
func HandLock(cmd *exec.Cmd, lock *os.File) {
	if lock != nil {
		cmd.ExtraFiles = []*os.File{lock}
	}
}

// EndWithXP does nothing: here a program runs from its start, with nobody to resume it, so none is left that never
// ran, and what outlives xp with its lock keeps the next command waiting.
func EndWithXP() {}

// OutliveXP does nothing: here an editor is in nothing that ends with xp.
func OutliveXP(*exec.Cmd) {}
