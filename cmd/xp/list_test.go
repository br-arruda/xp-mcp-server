package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestListIterationsPrintsEveryIterationOpenAndClosedWithItsCountsAndStatusNarrowsIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "status", "1", "done")
	runXP(t, checkout, "create", "iteration", "2", "Second")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--criterion", "It works.", "2", "Story two")
	closed, err := mustOpen(t, checkout).CloseIteration(core.IterationClosing{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "list", "iterations")
	open, _, _ := runXP(t, checkout, "list", "iterations", "--status", "open")
	none, _, _ := runXP(t, checkout, "list", "iterations", "--project", "feature-a", "--status", "closed")

	date := closed.ClosedAt
	want := "Project feature-a\n\n" +
		"LABEL  STATUS  ENDING    CLOSED" + strings.Repeat(" ", len(date)-len("CLOSED")) + "  PENDING  IN PROGRESS  DONE  DISCARDED  TITLE\n" +
		"1      closed  finished  " + date + "  0        0            1     0          First\n" +
		"2      open    -         -" + strings.Repeat(" ", len(date)-1) + "  1        0            0     0          Second\n"
	if listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list iterations: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
	if !strings.Contains(open, "\n2 ") || strings.Contains(open, "\n1 ") {
		t.Errorf("xp list iterations --status open printed %q, want only iteration 2", open)
	}
	if !strings.Contains(none, "\n1 ") || strings.Contains(none, "\n2 ") {
		t.Errorf("xp list iterations --status closed printed %q, want only iteration 1", none)
	}
}

func TestListItemsPrintsTheStoriesAndSpikesInTheOrderOfTheBacklogAndStoriesOrSpikesOnlyOneType(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "create", "iteration", "2", "Second")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--criterion", "It works.", "2", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--criterion", "It works.", "3", "Story three")
	runXP(t, checkout, "status", "1", "done")
	runXP(t, checkout, "delete", "3")

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "items"}, "Project feature-a\n\n" +
			"LABEL  TYPE   ITERATION  STATUS   ESTIMATE  TITLE\n" +
			"1      story  1          done     2         Story one\n" +
			"S1     spike  1          pending  30min     Spike one\n" +
			"2      story  2          pending  -         Story two\n"},
		{[]string{"list", "stories", "--status", "pending"}, "Project feature-a\n\n" +
			"LABEL  TYPE   ITERATION  STATUS   ESTIMATE  TITLE\n" +
			"2      story  2          pending  -         Story two\n"},
		{[]string{"list", "spikes", "--project", "feature-a"}, "Project feature-a\n\n" +
			"LABEL  TYPE   ITERATION  STATUS   ESTIMATE  TITLE\n" +
			"S1     spike  1          pending  30min     Spike one\n"},
		{[]string{"list", "items", "--iteration", "2"}, "Project feature-a\n\n" +
			"LABEL  TYPE   ITERATION  STATUS   ESTIMATE  TITLE\n" +
			"2      story  2          pending  -         Story two\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != run.want || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.want)
		}
	}
	_, stderr, status := runXP(t, checkout, "list", "items", "--status", "deleted")
	if want := `xp list: unknown item status "deleted"; use one of "pending", "in_progress", "done", "discarded"` + "\n"; stderr != want || status != 1 {
		t.Errorf("xp list items --status deleted: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestListProjectsPrintsTheProjectsOfThisRepositoryWithTheirStatus(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	none, _, _ := runXP(t, checkout, "list", "projects")
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "project", "feature-b")

	listed, stderr, status := runXP(t, checkout, "list", "projects")

	if want := "There is no project in this repository.\n"; none != want {
		t.Errorf("xp list projects without projects printed %q, want %q", none, want)
	}
	if want := "LABEL      STATUS\nfeature-a  open\nfeature-b  open\n"; listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list projects: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
}

func TestAListWithNothingInItSaysSoInsteadOfPrintingAnEmptyTable(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	runXP(t, checkout, "create", "project", "feature-a")

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "iterations"}, "Project feature-a\n\nThere is no iteration in this project.\n"},
		{[]string{"list", "iterations", "--status", "closed"}, "Project feature-a\n\nThere is no closed iteration in this project.\n"},
		{[]string{"list", "items"}, "Project feature-a\n\nThere is no story or spike to list in this project.\n"},
		{[]string{"list", "stories"}, "Project feature-a\n\nThere is no story to list in this project.\n"},
		{[]string{"list", "spikes", "--status", "done"}, "Project feature-a\n\nThere is no spike to list in this project.\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != run.want || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.want)
		}
	}
}

func mustOpen(t *testing.T, checkout string) core.Workspace {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}
