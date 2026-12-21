package shell_test

import (
	"runtime"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
)

func TestAWordIsQuotedOnlyWhenTheShellOfTheSystemWouldSplitOrChangeIt(t *testing.T) {
	words := map[string]string{
		"xp": "xp", "git=/usr/bin/git": "git=/usr/bin/git", "a,b:c@d%e+f-g_h.i": "a,b:c@d%e+f-g_h.i",
		"my tools": "'my tools'", "$HOME": "'$HOME'", "a;b": "'a;b'", "": "''",
	}
	if runtime.GOOS == "windows" {
		// PowerShell takes \ and a ~ inside a word as they are, and writes ' twice inside quotes.
		words[`C:\Users\RUNNER~1\git.exe`] = `C:\Users\RUNNER~1\git.exe`
		words[`C:\it's\git.exe`] = `'C:\it''s\git.exe'`
		words["~"] = "'~'"
	} else {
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
