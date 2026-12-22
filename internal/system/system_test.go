package system_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestOnWindowsXPIsCalledXPHoweverItWasStarted(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	for _, started := range []string{"xp", "xp.exe", "XP", "XP.EXE", `C:\Program Files\xp\xp.exe`, "C:/tools/Xp.Exe", `.\xp`} {
		if got := system.ProgramName(started); got != "xp" {
			t.Errorf("started as %s, xp is called %q, want xp", started, got)
		}
	}
}

func TestOutsideWindowsAProgramIsCalledByTheNameOfItsFile(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	for started, want := range map[string]string{"xp": "xp", "/usr/local/bin/xp-dev": "xp-dev", "./XP": "XP", "xp.exe": "xp.exe"} {
		if got := system.ProgramName(started); got != want {
			t.Errorf("started as %s, the program is called %q, want %q", started, got, want)
		}
	}
}
