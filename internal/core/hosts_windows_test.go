package core_test

import (
	"os/exec"
	"testing"
)

func inAGroupOfItsOwn(*exec.Cmd) {}

// stopWithItsGit ends the command at once, as a kill and as Ctrl-C both do on Windows, where xp takes no Ctrl-C of its
// console, and its git ends with it, in the job that only xp holds.
func stopWithItsGit(_ *testing.T, cmd *exec.Cmd, _ bool) { _ = cmd.Process.Kill() }
