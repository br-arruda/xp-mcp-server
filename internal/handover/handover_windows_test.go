package handover_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}

func TestTheLinesThatAddXPToTheAssistantsGiveThemItsPathAsItIsInEitherPowerShell(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	heard := make(chan []string, 1)
	for _, assistant := range []string{"claude", "codex"} {
		standin.Program(t, filepath.Join(folder, assistant), func(call *standin.Call) standin.Then {
			heard <- append([]string{assistant}, call.Args...)
			return standin.Exit(0)
		})
	}
	for _, command := range []string{`C:\Program Files\xp\xp.exe`, `C:\Users\ana\it's\xp.exe`, `C:\Users\ana\$tools\xp.exe`, "xp"} {
		machine := aMachine(t, "claude", "codex")
		machine.Command = command
		wants := [][]string{{"claude", "mcp", "add", "--scope", "user", "xp", "--", command, "mcp"}, {"codex", "mcp", "add", "xp", "--", command, "mcp"}}
		steps := machine.Steps()
		if len(steps) != len(wants) {
			t.Fatalf("the steps are %#v, want one for each assistant", steps)
		}
		for n, step := range steps {
			for name, paste := range standin.PowerShells() {
				output, err := paste(t.Context(), step.Command).CombinedOutput()
				var got []string
				select {
				case got = <-heard:
				default:
				}
				if err != nil || !slices.Equal(got, wants[n]) {
					t.Errorf("in %s, %s gave %q (%v, %s), want %q", name, step.Command, got, err, output, wants[n])
				}
			}
		}
	}
}
