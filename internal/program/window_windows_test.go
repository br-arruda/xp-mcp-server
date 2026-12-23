package program_test

import (
	"context"
	"os/exec"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"golang.org/x/sys/windows"
)

func TestOnWindowsNoProgramThatXPStartsOpensAConsoleWindow(t *testing.T) {
	for name, cmd := range map[string]*exec.Cmd{
		"git":               program.Command(context.Background(), "git", "--version"),
		program.PreCommit:   program.Command(context.Background(), program.PreCommit, "--version"),
		"the version of xp": program.AskedForItsVersion(context.Background(), `C:\tools\xp.exe`),
	} {
		attributes := cmd.SysProcAttr
		if attributes == nil || attributes.CreationFlags&windows.CREATE_NO_WINDOW == 0 || !attributes.HideWindow {
			t.Errorf("%s is started with %+v, want it with no console window and hidden", name, attributes)
		}
	}
}
