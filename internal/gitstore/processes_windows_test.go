package gitstore_test

import (
	"os/exec"
	"testing"
)

func inAGroupOfItsOwn(*exec.Cmd) {}

func killWithAllThatItStarted(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	t.Skip("a test kills a command together with the git that it runs only on Linux and macOS; story 162 brings it to Windows")
}
