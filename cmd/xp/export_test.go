package main

import (
	"fmt"
	"io"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var Run = run

var CopySkill = &copySkill

var WriteAgentContent = &writeAgentContent

var InZone = inZone

// AnswerForms has the forms answered by a test, in place of a person at a terminal.
func AnswerForms(t *testing.T, run func(tea.Model) error, printed io.Writer) {
	before := findPerson
	findPerson = func() *person {
		return &person{
			run: run,
			print: func(shown ...any) tea.Cmd {
				return func() tea.Msg { _, _ = fmt.Fprintln(printed, shown...); return nil }
			},
			lend: func(program tea.ExecCommand, after tea.ExecCallback) tea.Cmd {
				return func() tea.Msg { return after(program.Run()) }
			},
		}
	}
	t.Cleanup(func() { findPerson = before })
}
