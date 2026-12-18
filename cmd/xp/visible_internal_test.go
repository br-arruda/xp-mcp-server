package main

import "testing"

func TestATextFromElsewhereIsShownWithWhatATerminalWouldObey(t *testing.T) {
	for given, want := range map[string]string{
		"Olá, 日本\n\tok":           "Olá, 日本\n\tok",
		"a\x1b[31mb\x07\rc\x7f":   "a␛[31mb␇␍c␡",
		"a\u009b31m\u202eb\u2066": "a<U+009B>31m<U+202E>b<U+2066>",
	} {
		if got := visible(given); got != want {
			t.Errorf("visible(%q) = %q, want %q", given, got, want)
		}
	}
	if got := visibleInALine("a\n\tb\x1b"); got != "a␊␉b␛" {
		t.Errorf("visibleInALine() = %q", got)
	}
}
