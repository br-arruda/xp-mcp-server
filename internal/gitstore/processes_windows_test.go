package gitstore_test

import (
	"os/exec"
	"testing"
)

func inAGroupOfItsOwn(*exec.Cmd) {}

// killWithAllThatItStarted kills the command alone: on Windows what it started is in a job that only it holds, and
// ends with it.
func killWithAllThatItStarted(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
}
