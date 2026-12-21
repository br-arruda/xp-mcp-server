// Package shell writes the lines that xp gives a person to paste, for the shell of their system: a POSIX shell, and on
// Windows both cmd and PowerShell.
package shell

import (
	"regexp"
	"runtime"
	"strings"
)

var (
	plainForPOSIX = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
	// cmd and PowerShell take \ as it is, and a ~ or an @ that does not start the word; PowerShell makes a list of words
	// with a comma.
	plainForWindows = regexp.MustCompile(`^[A-Za-z0-9_+=:./\\-][A-Za-z0-9_@+=:./\\~-]*$`)
)

// Word makes word one word for the shell, so that the line to paste runs what it says.
func Word(word string) string {
	if runtime.GOOS != "windows" {
		if plainForPOSIX.MatchString(word) {
			return word
		}
		return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	switch {
	case plainForWindows.MatchString(word):
		return word
	// Inside double quotes PowerShell changes $ and `, and cmd only a % that closes the name of a variable it has; a
	// name of Windows has no ".
	case !strings.ContainsAny(word, "$`\""):
		return `"` + word + `"`
	}
	// Only PowerShell takes single quotes, inside which nothing changes but '', which is one '.
	return "'" + strings.ReplaceAll(word, "'", "''") + "'"
}
