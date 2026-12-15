package main_test

import (
	"os"
	"path/filepath"
	"reflect"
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

func TestListProjectsListsAFolderThatIsNotAProjectOfThisRepositoryWithItsProblem(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	runXP(t, checkout, "create", "project", "feature-a")
	database := core.DatabasePath(home, "acme", "sample", "feature-a")
	content, err := os.ReadFile(database)
	if err != nil {
		t.Fatal(err)
	}
	copied := core.DatabasePath(home, "acme", "sample", "feature-a-copy")
	if err := os.MkdirAll(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, content, 0o600); err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "list", "projects")
	asJSON, _, _ := runXP(t, checkout, "list", "projects", "--output", "json")

	problem := `the folder "feature-a-copy" holds the record of project "feature-a" and is not a project of this repository`
	if want := "LABEL           STATUS\nfeature-a       open\nfeature-a-copy  " + problem + "\n"; listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list projects: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
	want := map[string]any{"projects": []any{
		map[string]any{"label": "feature-a", "status": "open"},
		map[string]any{"label": "feature-a-copy", "problem": problem},
	}}
	if printed := decodeOutput(t, "json", asJSON); !reflect.DeepEqual(printed, want) {
		t.Errorf("xp list projects --output json printed %q, want %v", asJSON, want)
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

func TestShowIterationPrintsOneIterationWholeWithAllItsItemsInOrder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "status", "1", "done")
	runXP(t, checkout, "status", "--reason", "Not needed", "S1", "discarded")
	runXP(t, checkout, "create", "iteration", "2", "Second")
	closed, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Spike S1 was not needed"})
	if err != nil {
		t.Fatal(err)
	}

	shown, stderr, status := runXP(t, checkout, "show", "iteration", "1")
	empty, _, _ := runXP(t, checkout, "show", "iteration", "--project", "feature-a", "2")
	_, unknown, unknownStatus := runXP(t, checkout, "show", "iteration", "9")

	want := "Iteration 1: First\nStatus: closed\nCreated: " + closed.CreatedAt + "\nClosed: " + closed.ClosedAt + ", ended\n" +
		"Reason: Spike S1 was not needed\n\n" +
		"LABEL  TYPE   STATUS     ESTIMATE  TITLE\n" +
		"1      story  done       2         Story one\n" +
		"S1     spike  discarded  30min     Spike one\n"
	if shown != want || stderr != "" || status != 0 {
		t.Errorf("xp show iteration 1: printed %q, error output %q, exit status %d; want %q, nothing and 0", shown, stderr, status, want)
	}
	if want := "Status: open\n"; !strings.Contains(empty, want) || !strings.HasSuffix(empty, "\nThere is no story or spike in this iteration.\n") {
		t.Errorf("xp show iteration 2 printed %q, want it open and saying it has no story or spike", empty)
	}
	if want := `xp show: iteration "9" does not exist in project "feature-a"` + "\n"; unknown != want || unknownStatus != 1 {
		t.Errorf("xp show iteration 9: error output %q, exit status %d; want %q and 1", unknown, unknownStatus, want)
	}
}
