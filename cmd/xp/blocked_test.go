package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// The story 1 is blocked while it is in progress, and the story 2 while it is pending.
func projectWithBlocks(t *testing.T) (checkout, one, two string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It works.", "Story two")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It works.", "--depends-on", "2", "Story three")
	mustRun(t, checkout, "status", "1", "in_progress")
	mustRun(t, checkout, "edit", "--blocked", "The service is down", "1")
	mustRun(t, checkout, "edit", "--blocked", "The other machine is not ready", "2")
	lines := make([]string, 2)
	for n, number := range []string{"1", "2"} {
		item, err := workspace.ReadItem(core.ItemName{Number: number})
		if err != nil {
			t.Fatal(err)
		}
		lines[n] = item.Blocked + " (since " + core.LocalTime(item.BlockedAt) + ")"
	}
	return checkout, lines[0], lines[1]
}

func TestWhatIsBlockedIsShownApartWithTheReasonBelowTheTables(t *testing.T) {
	checkout, one, two := projectWithBlocks(t)

	backlog := unpadded(mustRun(t, checkout, "backlog"))
	items := mustRun(t, checkout, "list", "items", "--status", "blocked")
	iteration := mustRun(t, checkout, "show", "iteration", "1")
	iterations := unpadded(mustRun(t, checkout, "list", "iterations"))
	ofType := mustRun(t, checkout, "backlog", "--type", "spike")

	for _, row := range []string{"\n| 1 | S | normal | blocked |", "\n| 2 | S | normal | blocked |", "\n| 3 | S | normal | waiting |",
		"\n**In progress:**\n\n- 1: on laptop, since ", "\n\n**Blocked:**\n\n- 1: " + one + "\n- 2: " + two + "\n"} {
		if !strings.Contains(backlog, row) {
			t.Errorf("xp backlog printed\n%s\nwant %q", backlog, row)
		}
	}
	if !strings.HasSuffix(items, "\n\n**Blocked:**\n\n- 1: "+one+"\n- 2: "+two+"\n") || strings.Contains(items, "Story three") {
		t.Errorf("xp list items --status blocked printed\n%s\nwant the two with their reasons", items)
	}
	if !strings.Contains(iteration, "\n\n**Blocked:**\n\n- 1: "+one+"\n- 2: "+two+"\n") {
		t.Errorf("xp show iteration printed\n%s\nwant the reasons", iteration)
	}
	if !strings.Contains(iterations, "| IN PROGRESS | READY | BLOCKED | WAITING | DONE |") || !strings.Contains(iterations, "| 0 | 0 | 2 | 1 | 0 |") {
		t.Errorf("xp list iterations printed\n%s\nwant the two blocked apart", iterations)
	}
	if strings.Contains(ofType, "Story") {
		t.Errorf("xp backlog --type spike printed\n%s\nwant no story", ofType)
	}
}

func TestTheBlockOfAnItemIsShownAndTakenAwayAtTheCommandLine(t *testing.T) {
	checkout, _, two := projectWithBlocks(t)

	shown := mustRun(t, checkout, "show", "2")
	_, refused, status := runXP(t, checkout, "status", "2", "in_progress")
	_, blank, blankStatus := runXP(t, checkout, "edit", "--blocked", " ", "2")
	free := mustRun(t, checkout, "edit", "--blocked", "", "2")

	if !strings.Contains(shown, "\n- **Status:** pending\n- **Blocked:** "+two+"\n") {
		t.Errorf("xp show printed\n%s\nwant the block below the status", shown)
	}
	if !strings.HasPrefix(refused, "xp status: story 2 is blocked: "+two+"; to start it, ") || status != 1 {
		t.Errorf("xp status in_progress: error output %q, exit status %d, want the reason and 1", refused, status)
	}
	if !strings.HasPrefix(blank, "xp edit: a block needs a reason in --blocked: ") || blankStatus != 1 {
		t.Errorf("xp edit --blocked with a blank: error output %q, exit status %d, want what is missing and 1", blank, blankStatus)
	}
	if strings.Contains(free, "Blocked") {
		t.Errorf("xp edit --blocked \"\" printed\n%s\nwant no block", free)
	}
	mustRun(t, checkout, "status", "2", "in_progress")
}

func TestTheCriteriaLeftAndTheListsOfSectionsSayWhyAnItemIsBlocked(t *testing.T) {
	checkout, one, two := projectWithBlocks(t)

	criteria := mustRun(t, checkout, "list", "criteria", "--status", "blocked")
	asJSON := mustRun(t, checkout, "list", "criteria", "--output", "json", "2")
	sections := mustRun(t, checkout, "list", "items", "--only", "acceptance_criteria")
	iterations := mustRun(t, checkout, "list", "iterations", "--output", "json")

	if want := "\n## Story 2: Story two\n\nIteration 1, blocked: " + two + ", normal priority; 0 of 1 met"; !strings.Contains(criteria, want) {
		t.Errorf("xp list criteria printed\n%s\nwant %q", criteria, want)
	}
	for _, part := range []string{`"status": "pending"`, `"blocked": "The other machine is not ready"`, `"blocked_at": "20`} {
		if !strings.Contains(asJSON, part) {
			t.Errorf("xp list criteria --output json printed\n%s\nwant %s", asJSON, part)
		}
	}
	if !strings.Contains(sections, "\n# Story 1: Story one (blocked: "+one+")\n") || !strings.Contains(sections, "\n# Story 3: Story three (waiting)\n") {
		t.Errorf("xp list items --only printed\n%s\nwant the reason beside the title", sections)
	}
	if !strings.Contains(iterations, `"blocked_items": 2`) {
		t.Errorf("xp list iterations --output json printed\n%s\nwant how many are blocked", iterations)
	}
}

func TestTheBlockedItemsOfTheBacklogAreSortedInEveryFormat(t *testing.T) {
	checkout, _, _ := projectWithBlocks(t)
	mustRun(t, checkout, "edit", "--priority", "high", "2")

	for _, format := range []string{"json", "yaml"} {
		printed := mustRun(t, checkout, "backlog", "--output", format, "--sort", "number")
		if first, second := strings.Index(printed, "Story one"), strings.Index(printed, "Story two"); first < 0 || first > second {
			t.Errorf("xp backlog --output %s --sort number printed\n%s\nwant 1 before 2", format, printed)
		}
	}
}

func TestAReasonOfManyLinesIsOneLineBelowTheTable(t *testing.T) {
	checkout, _, _ := projectWithBlocks(t)
	mustRun(t, checkout, "edit", "--blocked", "The machine\n    9  is not\tready", "2")

	if printed := mustRun(t, checkout, "backlog"); !strings.Contains(printed, "\n- 2: The machine 9 is not ready (since ") {
		t.Errorf("xp backlog printed\n%s\nwant the reason in one line", printed)
	}
}
