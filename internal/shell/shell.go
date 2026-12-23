// Package shell writes the lines that xp gives a person to paste, for the shell of their system: a POSIX shell, and on
// Windows PowerShell, whose words cmd takes too where it can.
package shell

import (
	"regexp"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

var (
	// zsh puts the path of a program for a word that starts with =, and bash and zsh take a command that starts with %
	// for a job.
	plainForPOSIX = regexp.MustCompile(`^[A-Za-z0-9_@+:,./-][A-Za-z0-9_@%+=:,./-]*$`)
	// cmd and PowerShell take \ as it is, and a ~ or an @ that does not start the word; PowerShell makes a list of words
	// with a comma.
	plainForWindows = regexp.MustCompile(`^[A-Za-z0-9_+=:./\\-][A-Za-z0-9_@+=:./\\~-]*$`)
)

// Word makes word one word for the shell, so that the line to paste runs what it says.
func Word(word string) string {
	if !system.Windows() {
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

// Line is the line that runs the program, the first of words, with the others as its arguments.
func Line(words ...string) string {
	quoted := make([]string, len(words))
	for n, word := range words {
		quoted[n] = Word(word)
	}
	// PowerShell takes a first word in quotes for a text, and runs it only after its operator of calls.
	if system.Windows() && len(quoted) > 0 && quoted[0] != words[0] {
		quoted[0] = "& " + quoted[0]
	}
	return strings.Join(quoted, " ")
}

// Both is the line that runs first and, only when it went well, then. Windows PowerShell 5.1 has no &&.
func Both(first, then string) string {
	if system.Windows() {
		return first + "; if ($?) { " + then + " }"
	}
	return first + " && " + then
}
