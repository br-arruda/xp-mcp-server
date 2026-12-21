// Package shell writes the lines that xp gives a person to paste, for the shell of their system: a POSIX shell, and
// PowerShell on Windows.
package shell

import (
	"regexp"
	"runtime"
	"strings"
)

var plain, quoteInQuotes = func() (*regexp.Regexp, string) {
	if runtime.GOOS == "windows" {
		return regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./\\-][A-Za-z0-9_@%+=:,./\\~-]*$`), "''"
	}
	return regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`), `'\''`
}()

// Word makes word one word for the shell, so that the line to paste runs what it says.
func Word(word string) string {
	if plain.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", quoteInQuotes) + "'"
}
