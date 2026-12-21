//go:build !windows

package editor

import "os/exec"

// Only Windows has batch files that a program cannot start by itself.
func writtenByXP(*exec.Cmd, string) {}
