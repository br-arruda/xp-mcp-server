//go:build !windows

package program

import "os/exec"

func withNoWindow(cmd *exec.Cmd) *exec.Cmd { return cmd }
