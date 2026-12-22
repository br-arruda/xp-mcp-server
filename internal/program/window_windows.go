package program

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// An assistant starts the server with no console, and Windows would open a window for each console program that
// it starts; what such a program asks there would wait, unseen, until its limit.
func withNoWindow(cmd *exec.Cmd) *exec.Cmd {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
	cmd.SysProcAttr.HideWindow = true
	return cmd
}
