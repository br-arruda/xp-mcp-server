package core_test

import (
	"os/exec"
	"testing"
)

func inAGroupOfItsOwn(*exec.Cmd) {}

func stopWithItsGit(t *testing.T, cmd *exec.Cmd, _ bool) {
	t.Helper()
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	t.Skip("a test stops a command together with the git that it runs, as Ctrl-C does, only on Linux and macOS; story 162 brings it to Windows")
}
