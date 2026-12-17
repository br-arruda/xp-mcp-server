package main

import (
	"fmt"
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
