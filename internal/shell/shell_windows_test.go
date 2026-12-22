package shell_test

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"unicode/utf16"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}

// pasted runs the line in a shell as a person who pasted it there, and answers how the shell ran it.
type pasted func(t *testing.T, line string) *exec.Cmd

// inCmd gives cmd the line as it is: /s takes away only the quotes around it.
func inCmd(t *testing.T, line string) *exec.Cmd {
	command := exec.CommandContext(t.Context(), "cmd.exe")
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + line + `"`}
	return command
}

// inPowerShell gives PowerShell the line as it is, in the encoding that it reads with no quoting of its own.
func inPowerShell(program string) pasted {
	return func(t *testing.T, line string) *exec.Cmd {
		var encoded []byte
		for _, unit := range utf16.Encode([]rune(line)) {
			encoded = append(encoded, byte(unit), byte(unit>>8))
		}
		return exec.CommandContext(t.Context(), program, "-NoProfile", "-NonInteractive", "-EncodedCommand",
			base64.StdEncoding.EncodeToString(encoded))
	}
}

func TestAPathThatXPPrintsToPasteReachesTheProgramAsItIsInCmdAndInPowerShell(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	heard := make(chan []string, 1)
	standin.Program(t, filepath.Join(folder, "tool"), func(call *standin.Call) standin.Then {
		heard <- call.Args
		return standin.Exit(0)
	})
	shells := map[string]pasted{"cmd": inCmd, "powershell": inPowerShell("powershell.exe")}
	if pwsh, err := exec.LookPath("pwsh"); err == nil {
		shells["pwsh"] = inPowerShell(pwsh)
	}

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
			output, err := paste(t, "tool --program "+word).CombinedOutput()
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
