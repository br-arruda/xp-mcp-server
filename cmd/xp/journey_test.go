package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAPersonAtTheTerminalTakesAStoryAndASpikeFromCreationToAClosedIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	for _, step := range []struct {
		args []string
		want string
	}{
		{[]string{"create", "project", "feature-a"}, `Project "feature-a" created.`},
		{[]string{"create", "iteration", "1", "First"}, `Iteration "1" created.`},
		{[]string{"create", "story", "--iteration", "1", "--criterion", "It works.", "--points", "2", "1", "Story one"},
			`Story "1" created in iteration "1".`},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainty", "Does it work?", "--time-box", "1h", "S1", "Spike one"},
			`Spike "S1" created in iteration "1".`},
		{[]string{"show", "1"}, "Story 1: Story one\nIteration: 1\nStatus: pending\nPoints: 2\nAcceptance criteria:\n  - It works."},
		{[]string{"show", "S1"}, "Spike S1: Spike one\nIteration: 1\nStatus: pending\nTime box: 1h\nUncertainties:\n  - Does it work?"},
		{[]string{"edit", "--title", "Story one, edited", "--criterion", "It still works.", "1"},
			"Story 1: Story one, edited\nIteration: 1\nStatus: pending\nPoints: 2\nAcceptance criteria:\n  - It still works."},
		{[]string{"move", "--before", "S1", "1"}, `Story "1" is now before "S1" in iteration "1".`},
		{[]string{"status", "1", "in_progress"}, `Story "1" of iteration "1" is now in_progress.`},
		{[]string{"status", "S1", "in_progress"}, `Spike "S1" of iteration "1" is now in_progress.`},
		{[]string{"status", "1", "done"}, `Story "1" of iteration "1" is now done.`},
		{[]string{"status", "--discovery", "It works.", "S1", "done"}, `Spike "S1" of iteration "1" is now done.`},
		{[]string{"close", "iteration", "1"}, `Iteration "1" is now closed, finished.`},
		{[]string{"backlog"}, "Project feature-a\n\nThere is no open iteration in this project.\nClosed iterations: 1"},
	} {
		stdout, stderr, status := runBuiltXP(t, checkout, step.args...)

		if stdout != step.want+"\n" || stderr != "" || status != 0 {
			t.Fatalf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0",
				step.args, stdout, stderr, status, step.want+"\n")
		}
	}
	spike, _, _ := runBuiltXP(t, checkout, "show", "S1")
	if !strings.Contains(spike, "Status: done\n") || !strings.Contains(spike, "Discovery: It works.\n") {
		t.Errorf("xp show S1 at the end printed %q, want the spike done with its discovery", spike)
	}
}
