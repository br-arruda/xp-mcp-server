package main

import (
	"io"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var Run = run

var CopySkill = &copySkill

var InZone = inZone

// AnswerForms has the forms answered by a test, in place of a person at a terminal.
func AnswerForms(t *testing.T, out io.Writer, run func(tea.Model) error) {
	before := findPerson
	findPerson = func() *person { return &person{out: out, run: run} }
	t.Cleanup(func() { findPerson = before })
}
