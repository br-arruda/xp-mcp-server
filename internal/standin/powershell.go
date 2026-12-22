package standin

import (
	"context"
	"encoding/base64"
	"os/exec"
	"runtime"
	"unicode/utf16"
)

// Pasted runs a line in a shell as a person who pasted it there.
type Pasted func(ctx context.Context, line string) *exec.Cmd

// PowerShells answers, by its name, each PowerShell that the lines that xp prints are for: Windows PowerShell, which
// every Windows has, and PowerShell 7 when the PATH finds it, which is the only one that another system may have.
func PowerShells() map[string]Pasted {
	shells := map[string]Pasted{}
	if runtime.GOOS == "windows" {
		shells["powershell"] = inPowerShell("powershell.exe")
	}
	if pwsh, err := exec.LookPath("pwsh"); err == nil {
		shells["pwsh"] = inPowerShell(pwsh)
	}
	return shells
}

// inPowerShell gives PowerShell the line as it is, in the encoding that it reads with no quoting of its own. The
// first use of its modules on a machine otherwise writes its progress, as CLIXML, among what the line prints.
func inPowerShell(program string) Pasted {
	return func(ctx context.Context, line string) *exec.Cmd {
		var encoded []byte
		for _, unit := range utf16.Encode([]rune("$ProgressPreference = 'SilentlyContinue'\n" + line)) {
			encoded = append(encoded, byte(unit), byte(unit>>8))
		}
		return exec.CommandContext(ctx, program, "-NoProfile", "-NonInteractive", "-EncodedCommand",
			base64.StdEncoding.EncodeToString(encoded))
	}
}
