//go:build unix

package core_test

import (
	"os/exec"
	"syscall"
	"testing"
)

func inAGroupOfItsOwn(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func stopWithItsGit(_ *testing.T, cmd *exec.Cmd, asCtrlC bool) {
	signal := syscall.SIGKILL
	if asCtrlC {
		signal = syscall.SIGINT
	}
	_ = syscall.Kill(-cmd.Process.Pid, signal)
}
