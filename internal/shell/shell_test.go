package shell_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestAWordIsQuotedOnlyWhenTheShellOfTheSystemWouldSplitOrChangeIt(t *testing.T) {
	for _, onWindows := range []bool{false, true} {
		t.Cleanup(system.Pretend(onWindows))
		words := map[string]string{"xp": "xp", "git=/usr/bin/git": "git=/usr/bin/git", "b:c@d+f-g_h.i": "b:c@d+f-g_h.i"}
		if onWindows {
			// What cmd and PowerShell both take: \ and a ~ inside a word as they are, and a word in double quotes. What
			// PowerShell would change inside them goes in single quotes, which only it takes, with ' written twice.
			words[`C:\Users\RUNNER~1\git.exe`] = `C:\Users\RUNNER~1\git.exe`
			words[`sh=C:\Program Files\Git\bin\sh.exe`] = `"sh=C:\Program Files\Git\bin\sh.exe"`
			words[`C:\it's\git.exe`] = `"C:\it's\git.exe"`
			words["a;b&c"] = `"a;b&c"`
			words["a,b"] = `"a,b"`
			words["@a"] = `"@a"`
			words["~"] = `"~"`
			words[""] = `""`
			words[`C:\$HOME\it's`] = `'C:\$HOME\it''s'`
			words["C:\\a`b"] = "'C:\\a`b'"
			words[`C:\100%\git.exe`] = `"C:\100%\git.exe"`
		} else {
			words["a%e"] = "a%e"
			words["a,b"] = "a,b"
			words["my tools"] = "'my tools'"
			words["$HOME"] = "'$HOME'"
			words["a;b"] = "'a;b'"
			words[""] = "''"
			words[`a\b`] = `'a\b'`
			words["it's"] = `'it'\''s'`
			words["a~b"] = "'a~b'"
			// zsh puts the path of a program for a word that starts with =, and bash and zsh take a command that starts
			// with % for a job; inside a word neither changes anything.
			words["=git"] = "'=git'"
			words["%1"] = "'%1'"
			words["/srv/a=b%c@d:e,f"] = "/srv/a=b%c@d:e,f"
		}
		for word, want := range words {
			if got := shell.Word(word); got != want {
				t.Errorf("on Windows %t, Word(%q) = %s, want %s", onWindows, word, got, want)
			}
		}
	}
}

func TestALineRunsItsFirstWordAsTheProgramAlsoWhenItIsQuoted(t *testing.T) {
	for _, line := range []struct {
		onWindows bool
		words     []string
		want      string
	}{
		{false, []string{"vi", "/srv/a b/settings.json"}, "vi '/srv/a b/settings.json'"},
		{false, []string{"/opt/my editor/ed", "-w", "f"}, "'/opt/my editor/ed' -w f"},
		{true, []string{"notepad", `C:\Users\a b\settings.json`}, `notepad "C:\Users\a b\settings.json"`},
		// PowerShell takes a first word in quotes for a text to print, and runs it only after its operator of calls.
		{true, []string{`C:\Program Files\Notepad++\notepad++.exe`, "-multiInst", `C:\f.json`}, `& "C:\Program Files\Notepad++\notepad++.exe" -multiInst C:\f.json`},
		{true, []string{`C:\$tools\ed.exe`, "f"}, `& 'C:\$tools\ed.exe' f`},
	} {
		t.Cleanup(system.Pretend(line.onWindows))
		if got := shell.Line(line.words...); got != line.want {
			t.Errorf("on Windows %t, Line(%q) = %s, want %s", line.onWindows, line.words, got, line.want)
		}
	}
}

func TestTheSecondOfTwoCommandsInALineRunsOnlyWhenTheFirstWentWellAlsoInPowerShellOfWindows(t *testing.T) {
	for onWindows, want := range map[bool]string{
		false: "xp edit settings && xp setup",
		// Windows PowerShell 5.1 refuses a line with &&.
		true: "xp edit settings; if ($?) { xp setup }",
	} {
		t.Cleanup(system.Pretend(onWindows))
		if got := shell.Both("xp edit settings", "xp setup"); got != want {
			t.Errorf("on Windows %t, Both() = %s, want %s", onWindows, got, want)
		}
	}
}
