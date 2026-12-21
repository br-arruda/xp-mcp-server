package shell_test

import (
	"runtime"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
)

func TestAWordIsQuotedOnlyWhenTheShellOfTheSystemWouldSplitOrChangeIt(t *testing.T) {
	words := map[string]string{"xp": "xp", "git=/usr/bin/git": "git=/usr/bin/git", "b:c@d+f-g_h.i": "b:c@d+f-g_h.i"}
	if runtime.GOOS == "windows" {
		// What cmd and PowerShell both take: \ and a ~ inside a word as they are, and a word in double quotes. What
		// either would change inside them goes in single quotes, which only PowerShell takes, with ' written twice.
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
		words[`C:\100%\git.exe`] = `'C:\100%\git.exe'`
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
	}
	for word, want := range words {
		if got := shell.Word(word); got != want {
			t.Errorf("Word(%q) = %s, want %s", word, got, want)
		}
	}
}
