package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// visible shows what a terminal would obey in a text that came from elsewhere. Only the ends of line and the tabs
// keep their meaning.
func visible(text string) string {
	var shown strings.Builder
	for _, r := range text {
		switch {
		case r == '\n', r == '\t':
			shown.WriteRune(r)
		case r < 0x20:
			shown.WriteRune('␀' + r)
		case r == 0x7f:
			shown.WriteRune('␡')
		case r >= 0x80 && r < 0xa0, isDirection(r):
			fmt.Fprintf(&shown, "<U+%04X>", r)
		default:
			shown.WriteRune(r)
		}
	}
	return shown.String()
}

// isDirection is of the characters that change the order in which the others are read.
func isDirection(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

func visibleInALine(text string) string {
	return strings.NewReplacer("\n", "␊", "\t", "␉").Replace(visible(text))
}

// toAPerson is the output or the error of xp at a terminal: what is written there is seen, and nothing in it is obeyed but
// what xp made. A pipe or a file has the bytes as they are.
type toAPerson struct{ file *os.File }

var errorOutput = shownToAPerson(os.Stderr)

func shownToAPerson(file *os.File) io.Writer {
	if isDeviceOfAPerson(file) {
		return toAPerson{file}
	}
	return file
}

func (t toAPerson) Write(given []byte) (int, error) {
	text := string(given)
	var shown strings.Builder
	for len(text) > 0 {
		at, made := len(text), ""
		for _, one := range madeByXP {
			if n := strings.Index(text, one); n >= 0 && n < at {
				at, made = n, one
			}
		}
		shown.WriteString(visible(text[:at]) + made)
		text = text[at+len(made):]
	}
	_, err := io.WriteString(t.file, shown.String())
	return len(given), err
}

// madeByXP is what xp wrote to be obeyed by a terminal, as the link of a commit.
var madeByXP []string

// isReadByAPerson is true at any terminal, also one of which TERM says nothing, where the style is left out but what a
// terminal would obey is shown all the same.
func isReadByAPerson(out io.Writer) bool {
	file, isFile := fileOf(out).(*os.File)
	return isFile && isDeviceOfAPerson(file)
}

// fileOf is the file under the output, for what has to reach it as it is, as a program that the person uses.
func fileOf(out io.Writer) io.Writer {
	if person, isToAPerson := out.(toAPerson); isToAPerson {
		return person.file
	}
	return out
}
