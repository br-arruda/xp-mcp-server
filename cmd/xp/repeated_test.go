package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestCriteriaAndUncertaintiesGivenMoreThanOnceAreAllKeptAsAListInTheirOrder(t *testing.T) {
	for _, run := range []struct {
		name  string
		given []string
		want  string
	}{
		{"once", []string{"It prints\nthe type."}, "It prints\nthe type."},
		{"three times", []string{"It prints the type.", "It sorts.", "It filters."}, "- It prints the type.\n- It sorts.\n- It filters."},
		{"of several lines", []string{"It prints:\n\n```\na\n```\n", "It sorts."}, "- It prints:\n\n  ```\n  a\n  ```\n- It sorts."},
		{"already a list", []string{"- It prints.\n- It sorts.", "It filters."}, "- It prints.\n- It sorts.\n- It filters."},
		{"with an empty one", []string{"", "It filters."}, "- It filters."},
	} {
		t.Run(run.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			mustRun(t, checkout, "create", "project", "feature-a")
			mustRun(t, checkout, "create", "iteration", "First")
			repeated := func(command []string, name string, last ...string) []string {
				for _, value := range run.given {
					command = append(command, name, value)
				}
				return append(command, last...)
			}

			mustRun(t, checkout, repeated([]string{"create", "story", "--iteration", "1"}, "--acceptance-criteria", "Story")...)
			mustRun(t, checkout, repeated([]string{"create", "spike", "--iteration", "1", "--time-box", "2h"}, "--uncertainties", "Spike")...)
			mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "Before.", "Edited")
			mustRun(t, checkout, repeated([]string{"edit"}, "--acceptance-criteria", "3")...)

			for number, heading := range map[string]string{"1": "Acceptance criteria", "2": "Uncertainties", "3": "Acceptance criteria"} {
				if text, want := mustRun(t, checkout, "show", "text", number), "\n## "+heading+"\n\n"+run.want+"\n"; text != want {
					t.Errorf("the text of %s is\n%s\nwant\n%s", number, text, want)
				}
			}
		})
	}
}

func TestCriteriaThatAreAllEmptyAreRefusedAsAnEmptyOneIs(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	_, once, _ := runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "", "Story")
	_, twice, status := runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "", "--acceptance-criteria", "", "Story")

	if twice != once || status != 1 {
		t.Errorf("two empty criteria: error output %q, exit status %d; want %q and 1", twice, status, once)
	}
}

func TestTheHelpSaysWhichFlagsMakeAList(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	for command, times := range map[string]int{"create story": 1, "create spike": 1, "edit": 2} {
		if shown := mustRun(t, checkout, append(strings.Fields(command), "--help")...); strings.Count(shown, "; given more than once, each is an item of a list") != times {
			t.Errorf("xp %s --help printed %q, want %d flags that make a list", command, shown, times)
		}
	}
}
