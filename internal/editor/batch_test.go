package editor_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/editor"
)

func TestABatchEditorIsCalledByALineOfCmdWithThePathOfTheFileInAVariable(t *testing.T) {
	line, err := editor.BatchLine(`C:\Program Files\R&D ^1\code.cmd`, []string{"--wait", "it's & ^ !x!"})
	want := `cmd.exe /d /v:off /s /c ""C:\Program Files\R&D ^1\code.cmd" "--wait" "it's & ^ !x!" "%` + editor.FileVariable + `%""`
	if err != nil || line != want {
		t.Errorf("BatchLine = %s, %v; want %s", line, err, want)
	}
}

func TestAnArgumentOfABatchEditorThatTheLineCannotCarryIsRefusedSayingWhich(t *testing.T) {
	for _, test := range []struct {
		program string
		args    []string
		says    string
	}{
		{`C:\ed\code.cmd`, []string{"-n", "%OS%"}, `the argument "%OS%" of the editor C:\ed\code.cmd, a batch file, has a %, which cmd.exe would take for a variable`},
		{`C:\ed\code.cmd`, []string{`a"b`}, `the argument "a\"b" of the editor C:\ed\code.cmd, a batch file, has a ", which would end its quotes in the line of cmd.exe`},
		{`C:\ed\code.cmd`, []string{"a\nb"}, `the argument "a\nb" of the editor C:\ed\code.cmd, a batch file, has a line break, which would end the line of cmd.exe`},
		{`C:\ed\code.cmd`, []string{`C:\dir\`}, `the argument "C:\\dir\\" of the editor C:\ed\code.cmd, a batch file, ends in \, which the program behind the batch file would take together with the quote after it`},
		{`C:\100%\code.cmd`, nil, `the path of the editor C:\100%\code.cmd, a batch file, has a %, which cmd.exe would take for a variable`},
	} {
		if line, err := editor.BatchLine(test.program, test.args); err == nil || err.Error() != test.says {
			t.Errorf("BatchLine(%s, %q) = %s, %v; want the refusal %q", test.program, test.args, line, err, test.says)
		}
	}
}
