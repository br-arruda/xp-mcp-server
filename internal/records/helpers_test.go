package records_test

import (
	"bytes"
	"strings"
)

func withWindowsLineEnds(text string) []byte {
	return bytes.ReplaceAll([]byte(text), []byte("\n"), []byte("\r\n"))
}

// Of the spaces around a title markdown says nothing, and a line break is of one kind.
func asATitle(given string) string {
	return strings.Trim(strings.ReplaceAll(given, "\r\n", "\n"), " ")
}

var hostileTitles = []string{
	"no", "yes", "on", "Y", "null", "~", "1.10", "42", "0x1F", "1e3", "1_000", "12:30:45", "2026-01-02", "=", "<<",
	"key: value", "ends with a colon:", ": starts with one", "- starts with a dash", "# starts with a hash", "closes #12 # and 13",
	"? a", "`code` first", "*bold* first", "&anchor", "!tag", "%percent", "@name", "[ ] a box", "{a: b}", "| pipe", "> quote",
	`"quoted" first`, "it's 'quoted'", "'quoted'", `C:\new\table`, `trailing \`, "a\ttab", "two\nlines", "a\r\nb", "---", "...", "+++",
	"café \U0001F680", "\U0001F680: #1 'a' \"b\"", "\U0001F680\ttab", " spaces around ", "a\u2028b", "a\u0085b", "nbsp\u00a0", "\ufeffmark",
	strings.Repeat("a long title, with commas: and colons # and hashes; ", 20) + "end",
}
