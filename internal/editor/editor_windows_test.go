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

func TestOnWindowsABatchEditorThatTheLineOfCmdCannotCarryIsRefusedSayingWhereToChangeIt(t *testing.T) {
	program := filepath.Join(t.TempDir(), "ed.cmd")
	if err := os.WriteFile(program, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	chosen, err := editor.Choose(editor.Editor{Program: program, Args: []string{"--wait", "%OS%"}}, `C:\xp\config.toml`)
	if err != nil {
		t.Fatal(err)
	}

	cmd, err := chosen.Command(t.Context(), `C:\x\a.md`)

	want := `the argument "%OS%" of the editor ` + program + `, a batch file, has a %, which cmd.exe would take for a variable; change the table [editor] of C:\xp\config.toml`
	if cmd != nil || err == nil || err.Error() != want {
		t.Errorf("Command of a batch editor with an argument that cmd.exe would expand = %v, %v; want no command and the refusal %q", cmd, err, want)
	}
	if err := chosen.Startable(); err == nil || err.Error() != want {
		t.Errorf("Startable of that editor = %v, want the refusal %q", err, want)
	}
}
