package main_test

import (
	"strings"
	"testing"
)

func shownOn(columns, rows int, sent ...string) string {
	screen := newScreen(columns, rows)
	for _, part := range sent {
		_, _ = screen.Write([]byte(part))
	}
	return screen.text()
}

func TestAScreenShowsTheLinesThatItWasSentAndNoSpaceThatEndsOne(t *testing.T) {
	for sent, want := range map[string]string{
		"one\r\ntwo\r\n":           "one\ntwo\n",
		"one\r\n\r\nthree\r\n":     "one\n\nthree\n",
		"Delete? [d or Enter] ":    "Delete? [d or Enter]",
		"  in a folder  \r\nend":   "  in a folder\nend",
		"a\tb\r\n":                 "a       b\n",
		"gone\b\b\b\bback\r\n":     "back\n",
		"over\rUNDER and more\r\n": "UNDER and more\n",
	} {
		if got := shownOn(80, 24, sent); got != want {
			t.Errorf("sent %q, the screen shows %q, want %q", sent, got, want)
		}
	}
}

func TestAScreenShowsWhatAConsoleRepaintsInItsPlace(t *testing.T) {
	got := shownOn(80, 24,
		"\x1b[?9001h\x1b[?1004h",
		"\x1b[?25l\x1b[2J\x1b[m\x1b[Hfirst\r\nsecond\x1b]0;C:\\tools\\xp.exe\a\x1b[?25h",
		"\x1b[4;1Hfourth\x1b[1;7Hline\x1b[2;1H\x1b[K2nd\x1b[5;1H")

	if want := "first line\n2nd\n\nfourth\n"; got != want {
		t.Errorf("the screen shows %q, want %q", got, want)
	}
}

func TestAScreenShowsTheSpacesThatAConsoleDidNotWrite(t *testing.T) {
	for sent, want := range map[string]string{
		"a\x1b[3X\x1b[3Cb\r\n":                    "a   b\n",
		"abcdef\x1b[4D\x1b[2Xz\r\n":               "abz ef\n",
		"abcdef\x1b[3G\x1b[K\r\n":                 "ab\n",
		"abcdef\x1b[3G\x1b[1K\r\n":                "   def\n",
		"one\r\ntwo\x1b[1;2H\x1b[J":               "o",
		"abcdef\x1b[2G\x1b[2P\r\n":                "adef\n",
		"abcdef\x1b[2G\x1b[2@\r\n":                "a  bcdef\n",
		"ab\x1b[3b\r\n":                           "abbbb\n",
		"one\r\ntwo\r\n\x1b[1;1H\x1b[M\x1b[2;1H":  "two\n",
		"one\r\ntwo\r\n\x1b[1;1H\x1b[Lz\x1b[4;1H": "z\none\ntwo\n",
	} {
		if got := shownOn(80, 24, sent); got != want {
			t.Errorf("sent %q, the screen shows %q, want %q", sent, got, want)
		}
	}
}

func TestAScreenKeepsTheLinesThatRolledAwayAndJoinsTheOnesThatItBroke(t *testing.T) {
	if got, want := shownOn(80, 3, "1\r\n2\r\n3\r\n4\r\n5\r\n"), "1\n2\n3\n4\n5\n"; got != want {
		t.Errorf("five lines on three rows show %q, want %q", got, want)
	}
	if got, want := shownOn(5, 3, "abcdefghijkl\r\nabcde\r\nfgh\r\n"), "abcdefghijkl\nabcde\nfgh\n"; got != want {
		t.Errorf("a line of twelve on five columns shows %q, want %q", got, want)
	}
	if got, want := shownOn(80, 3, "1\r\n2\r\n3\r\x1bM\x1bM\x1bMtop\x1b[3;1H"), "top\n1\n2"; got != want {
		t.Errorf("a line that comes in at the top shows %q, want %q", got, want)
	}
}

func TestAScreenWritesAStyleAndALinkInOneWayHoweverTheyCame(t *testing.T) {
	for sent, want := range map[string]string{
		"\x1b[38;5;252m\x1b[1mTITLE\x1b[0m rest\r\n":                     "\x1b[38;5;252m\x1b[1mTITLE\x1b[m rest\n",
		"\x1b[1;38;2;1;2;3mTITLE\x1b[22;39m rest\r\n":                    "\x1b[38;2;1;2;3m\x1b[1mTITLE\x1b[m rest\n",
		"\x1b[1mTI\x1b[1mTLE\x1b[m\r\n":                                  "\x1b[1mTITLE\x1b[m\n",
		"\x1b[4m\x1b[31mred\x1b[24m\x1b[39m\x1b[7m \x1b[27m\r\n":         "\x1b[31m\x1b[4mred\x1b[m\x1b[7m \x1b[m\n",
		"\x1b[38:2::1:2:3mx\x1b[m\r\n":                                   "\x1b[38;2;1;2;3mx\x1b[m\n",
		"commit \x1b]8;id=7;https://x.example/c\x1b\\abc\x1b]8;;\x1b\\)": "commit \x1b]8;;https://x.example/c\x1b\\abc\x1b]8;;\x1b\\)",
		"\x1b]8;;https://x.example\aabc\x1b]8;;\a\r\n":                   "\x1b]8;;https://x.example\x1b\\abc\x1b]8;;\x1b\\\n",
	} {
		if got := shownOn(80, 24, sent); got != want {
			t.Errorf("sent %q, the screen shows %q, want %q", sent, got, want)
		}
	}
}

func TestAScreenTakesWhatComesInPieces(t *testing.T) {
	if got, want := shownOn(80, 24, "\x1b", "[1", "mbo", "ld\x1b[", "m \xe2", "\x94\x82\r", "\n"), "\x1b[1mbold\x1b[m │\n"; got != want {
		t.Errorf("the screen shows %q, want %q", got, want)
	}
}

func TestAScreenAnswersWhatAConsoleAsksOfATerminalOnlyWhenItIsToldTo(t *testing.T) {
	var answered strings.Builder
	screen := newScreen(80, 24)
	_, _ = screen.Write([]byte("\x1b[c\x1b[6n"))
	screen.answer = func(answer string) { answered.WriteString(answer) }

	_, _ = screen.Write([]byte("one\r\ntwo\x1b[c\x1b[6n\x1b[?25l"))

	if want := "\x1b[?61c\x1b[2;4R"; answered.String() != want {
		t.Errorf("the screen answered %q, want %q", answered.String(), want)
	}
}

func TestAScreenShowsAWideCharacterOverTwoColumns(t *testing.T) {
	if got, want := shownOn(80, 24, "\x1b[1;1H世界\x1b[1;5H|\x1b[1;3H界!\r\n"), "世界!\n"; got != want {
		t.Errorf("the screen shows %q, want %q", got, want)
	}
}
