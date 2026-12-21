package editor

import (
	"os/exec"
	"syscall"
)

// writtenByXP has Go give the line as it is, with no quoting of its own.
func writtenByXP(cmd *exec.Cmd, line string) { cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line} }
