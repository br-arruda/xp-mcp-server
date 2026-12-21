package editor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// fileVariable carries the path of the file to cmd.exe, which expands % also inside quotes: in a variable it is
// expanded once, and nothing in it is read again.
const fileVariable = "XP_EDITED_FILE"

// Windows starts a .cmd or a .bat only through cmd.exe, which reads the line that Go writes for a program as cmd.exe
// does not: a path with a space or a & then reaches the editor broken, or runs as a command.
func isBatch(program string) bool {
	extension := filepath.Ext(program)
	return runtime.GOOS == "windows" && (strings.EqualFold(extension, ".cmd") || strings.EqualFold(extension, ".bat"))
}

func throughCmd(ctx context.Context, program string, args []string, file string) (*exec.Cmd, error) {
	line, err := batchLine(program, args)
	if err != nil {
		return nil, err
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		return nil, fmt.Errorf("the editor %s is a batch file, which only cmd.exe starts, and SystemRoot, which says where cmd.exe is, is not set", program)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(root, "System32", "cmd.exe"))
	cmd.Env = append(os.Environ(), fileVariable+"="+file)
	writtenByXP(cmd, line)
	return cmd, nil
}

// batchLine has every word in quotes, inside which cmd.exe runs nothing; /s takes away only the quotes around them
// all. /v:off keeps a ! as it is also where the system turns its expansion on.
func batchLine(program string, args []string) (string, error) {
	if strings.Contains(program, "%") {
		return "", fmt.Errorf("the path of the editor %s, a batch file, has a %%, which cmd.exe would take for a variable", program)
	}
	line := `cmd.exe /d /v:off /s /c ""` + program + `"`
	for _, arg := range args {
		var why string
		switch {
		case strings.Contains(arg, "%"):
			why = "has a %, which cmd.exe would take for a variable"
		case strings.Contains(arg, `"`):
			why = `has a ", which would end its quotes in the line of cmd.exe`
		case strings.ContainsAny(arg, "\r\n"):
			why = "has a line break, which would end the line of cmd.exe"
		case strings.HasSuffix(arg, `\`):
			why = `ends in \, which the program behind the batch file would take together with the quote after it`
		}
		if why != "" {
			return "", fmt.Errorf("the argument %q of the editor %s, a batch file, %s", arg, program, why)
		}
		line += ` "` + arg + `"`
	}
	return line + ` "%` + fileVariable + `%""`, nil
}
