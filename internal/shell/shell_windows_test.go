package shell_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}

// inCmd gives cmd the line as it is: /s takes away only the quotes around it.
func inCmd(ctx context.Context, line string) *exec.Cmd {
	command := exec.CommandContext(ctx, "cmd.exe")
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + line + `"`}
	return command
}

func TestAPathThatXPPrintsToPasteReachesTheProgramAsItIsInCmdAndInPowerShell(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	heard := make(chan []string, 1)
	standin.Program(t, filepath.Join(folder, "tool"), func(call *standin.Call) standin.Then {
		heard <- call.Args
		return standin.Exit(0)
	})
	shells := standin.PowerShells()
	shells["cmd"] = inCmd

	// A word with $ or ` is quoted in the only way that PowerShell keeps it, which cmd does not read: cmd gives the
	// program the quotes too.
	onlyPowerShell := map[string]bool{`C:\$HOME\git.exe`: true, "C:\\a`b\\git.exe": true}
	for _, path := range []string{
		`C:\Users\RUNNER~1\git.exe`, `C:\Program Files\Git\cmd\git.exe`, `C:\it's\git.exe`, `C:\a;b\git.exe`,
		`C:\a&b\git.exe`, `C:\a,b\git.exe`, `C:\100%\git.exe`, `C:\$HOME\git.exe`, "C:\\a`b\\git.exe", `C:\José\git.exe`,
		`~\git.exe`, `@git.exe`,
	} {
		word := shell.Word("git=" + path)
		for name, paste := range shells {
			want := []string{"--program", "git=" + path}
			if name == "cmd" && onlyPowerShell[path] {
				want[1] = word
			}
			output, err := paste(t.Context(), "tool --program "+word).CombinedOutput()
			var got []string
			select {
			case got = <-heard:
			default:
			}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("in %s, tool --program %s gave the program %q (%v, %s), want %q", name, word, got, err, output, want)
			}
		}
	}
}

func TestALineWhoseProgramIsInAFolderWithASpaceRunsItInEitherPowerShell(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "my tools")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	heard := make(chan []string, 1)
	program := standin.Program(t, filepath.Join(folder, "ed"), func(call *standin.Call) standin.Then {
		heard <- call.Args
		return standin.Exit(0)
	})
	shells := standin.PowerShells()
	line := shell.Line(program, `C:\a b\settings.json`)
	for name, paste := range shells {
		output, err := paste(t.Context(), line).CombinedOutput()
		var got []string
		select {
		case got = <-heard:
		default:
		}
		if want := []string{`C:\a b\settings.json`}; err != nil || !slices.Equal(got, want) {
			t.Errorf("in %s, %s gave the program %q (%v, %s), want %q", name, line, got, err, output, want)
		}
	}
}
