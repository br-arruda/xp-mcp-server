package main

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
)

// fieldText is a text that a field shows in its own way, with spaces in place of tabs, and that stays as it came until
// the person changes it.
type fieldText struct {
	text    *string
	came    string
	shownAs func(string) string
	cameAs  string
}

func keep(text *string, shownAs func(string) string) *fieldText {
	kept := &fieldText{text: text, shownAs: shownAs}
	kept.open(*text)
	return kept
}

func (k *fieldText) open(text string) {
	*k.text, k.came, k.cameAs = text, text, k.shownAs(withOneLineEnd(text))
}

func (k *fieldText) behind(shown string) string {
	if shown == k.cameAs {
		return k.came
	}
	return shown
}

func (k *fieldText) Get() string      { return withOneLineEnd(*k.text) }
func (k *fieldText) Set(shown string) { *k.text = k.behind(shown) }

// The fields of bubbles take each of the two characters of a line end of Windows for a line end.
func withOneLineEnd(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

func shownInALine(text string) string {
	field := textinput.New()
	field.SetValue(text)
	return field.Value()
}

func shownInLines(text string) string {
	field := textarea.New()
	field.SetValue(text)
	return field.Value()
}
