package editor_test

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/br-arruda/xp-mcp-server/internal/editor"
)

// The editor of a person may be a window with other files, which the end of xp must not close.
func TestOnWindowsTheEditorIsStartedOutsideTheJobOfXP(t *testing.T) {
	for _, name := range []string{"ed.exe", "ed.cmd"} {
		program := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(program, nil, 0o700); err != nil {
			t.Fatal(err)
		}
		cmd, err := editor.Editor{Program: program, Args: []string{"--wait"}}.Command(t.Context(), `C:\x\a.md`)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&windows.CREATE_BREAKAWAY_FROM_JOB == 0 {
			t.Errorf("%s is started with %+v, want it to leave the job of xp", name, cmd.SysProcAttr)
		}
	}
}
