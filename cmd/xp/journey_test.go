package main_test

import (
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAPersonAtTheTerminalTakesAStoryAndASpikeFromCreationToAClosedIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	story := "- **File:** " + xp.Inline(recordPath("feature-a/stories/S001.md")) + "\n"
	spike := "- **File:** " + xp.Inline(recordPath("feature-a/spikes/K002/README.md")) + "\n"

	for _, step := range []struct {
		args []string
		want string
	}{
		{[]string{"create", "project", "feature-a"}, saysCreated(t, checkout, "feature-a")},
		{[]string{"create", "iteration", "First"}, `Iteration 1 created.`},
		{[]string{"create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "--points", "2", "Story one"},
			`Story 1 created in iteration 1.`},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainties", "Does it work?", "--time-box", "1h", "Spike one"},
			`Spike 2 created in iteration 1.`},
		{[]string{"show", "1"}, "# Story 1: Story one\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n" + story + "\n## Acceptance criteria\n\n- [x] It works."},
		{[]string{"show", "2"}, "# Spike 2: Spike one\n\n- **Iteration:** 1\n- **Status:** pending\n- **Time box:** 1h\n" + spike + "\n## Uncertainties\n\nDoes it work?"},
		{[]string{"edit", "--title", "Story one, edited", "--acceptance-criteria", "- [x] It still works.", "1"},
			"# Story 1: Story one, edited\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n" + story + "\n## Acceptance criteria\n\n- [x] It still works."},
		{[]string{"edit", "--decisions", "- Two words, because one was not clear.", "1"},
			"# Story 1: Story one, edited\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n" + story +
				"\n## Acceptance criteria\n\n- [x] It still works.\n\n## Decisions\n\n- Two words, because one was not clear."},
		{[]string{"status", "1", "in_progress"}, `Story 1 of iteration 1 is now in_progress.`},
		{[]string{"status", "2", "in_progress"}, `Spike 2 of iteration 1 is now in_progress.`},
		{[]string{"status", "--result", "It is kept.", "1", "done"}, `Story 1 of iteration 1 is now done.`},
		{[]string{"status", "--decisions", "none", "--result", "It is kept.", "--findings", "It works.", "2", "done"}, `Spike 2 of iteration 1 is now done.`},
		{[]string{"close", "iteration", "1"}, `Iteration 1 is now closed, finished.`},
		{[]string{"backlog"}, "# Project feature-a\n\nThere is no open iteration in this project."},
	} {
		stdout, stderr, status := runBuiltXP(t, checkout, step.args...)

		if stdout != step.want+"\n" || stderr != "" || status != 0 {
			t.Fatalf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0",
				step.args, stdout, stderr, status, step.want+"\n")
		}
	}
	shown, _, _ := runBuiltXP(t, checkout, "show", "2")
	if !strings.Contains(shown, "- **Status:** done\n") || !strings.Contains(shown, "## Findings\n\nIt works.\n") {
		t.Errorf("xp show S1 at the end printed %q, want the spike done with its findings", shown)
	}
}
