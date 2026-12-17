package main_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestListIterationsPrintsEveryIterationOpenAndClosedWithItsCountsAndStatusNarrowsIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	runXP(t, checkout, "create", "iteration", "Second")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "It works.", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "It works.", "--depends-on", "2", "Story three")
	closed, err := mustOpen(t, checkout).CloseIteration(core.IterationClosing{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "list", "iterations")
	open, _, _ := runXP(t, checkout, "list", "iterations", "--status", "open")
	none, _, _ := runXP(t, checkout, "list", "iterations", "--project", "feature-a", "--status", "closed")

	date := core.LocalTime(closed.ClosedAt)
	want := "Project feature-a\n\n" +
		"NUMBER  STATUS  ENDING    CLOSED" + strings.Repeat(" ", len(date)-len("CLOSED")) + "  IN PROGRESS  READY  WAITING  DONE  DISCARDED  TITLE\n" +
		"1       closed  finished  " + date + "  0            0      0        1     0          First\n" +
		"2       open    -         -" + strings.Repeat(" ", len(date)-1) + "  0            1      1        0     0          Second\n"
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
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "create", "iteration", "Second")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "It works.", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "It works.", "Story three")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	runXP(t, checkout, "delete", "4")

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "items"}, "Project feature-a\n\n" +
			"NUMBER  TYPE   ITERATION  PRIORITY  STATUS  ESTIMATE  TITLE      NEEDS\n" +
			"2       spike  1          normal    ready   30min     Spike one\n" +
			"1       story  1          normal    done    2         Story one\n" +
			"3       story  2          normal    ready   -         Story two\n"},
		{[]string{"list", "stories", "--status", "pending"}, "Project feature-a\n\n" +
			"NUMBER  TYPE   ITERATION  PRIORITY  STATUS  ESTIMATE  TITLE      NEEDS\n" +
			"3       story  2          normal    ready   -         Story two\n"},
		{[]string{"list", "spikes", "--project", "feature-a"}, "Project feature-a\n\n" +
			"NUMBER  TYPE   ITERATION  PRIORITY  STATUS  ESTIMATE  TITLE      NEEDS\n" +
			"2       spike  1          normal    ready   30min     Spike one\n"},
		{[]string{"list", "items", "--iteration", "2"}, "Project feature-a\n\n" +
			"NUMBER  TYPE   ITERATION  PRIORITY  STATUS  ESTIMATE  TITLE      NEEDS\n" +
			"3       story  2          normal    ready   -         Story two\n"},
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

func TestListProjectsPrintsTheProjectsOfThisRepository(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	none, _, _ := runXP(t, checkout, "list", "projects")
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "project", "feature-b")

	listed, stderr, status := runXP(t, checkout, "list", "projects")

	if want := "There is no project in this repository.\n"; none != want {
		t.Errorf("xp list projects without projects printed %q, want %q", none, want)
	}
	if want := "LABEL\nfeature-a\nfeature-b\n"; listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list projects: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
}

func TestListProjectsListsAProjectThatIsNotOfThisRepositoryWithItsProblem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")
	if err := os.MkdirAll(recordPath("feature-b"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath("feature-b/project.md"), []byte("---\nrepository: other.example/acme/sample\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "list", "projects")
	asJSON := mustRun(t, checkout, "list", "projects", "--output", "json")

	problem := `project "feature-b" belongs to the repository other.example/acme/sample, not to example.com/acme/sample`
	if want := "LABEL\nfeature-a\nfeature-b\n\nTo correct by hand:\n  " + problem + "\n"; listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list projects: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
	want := map[string]any{"projects": []any{
		map[string]any{"label": "feature-a"}, map[string]any{"label": "feature-b", "problems": []any{problem}},
	}}
	if printed := decodeOutput(t, "json", asJSON); !reflect.DeepEqual(printed, want) {
		t.Errorf("xp list projects --output json printed %q, want %v", asJSON, want)
	}
}

func TestARecordThatHasToBeCorrectedIsSaidByEveryListThatHasIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/it01/S001.md")
	content, err := os.ReadFile(story)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(story, []byte(strings.Replace(string(content), "pending", "waiting", 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"backlog"}, {"list", "items"}, {"list", "iterations"}, {"show", "iteration", "1"}, {"show", "1"}} {
		if printed := mustRun(t, checkout, args...); !strings.Contains(printed, "\n\nTo correct by hand:\n  "+story+":3: ") {
			t.Errorf("xp %v printed %q, want what to correct in %s", args, printed, story)
		}
	}
}

func TestAListWithNothingInItSaysSoInsteadOfPrintingAnEmptyTable(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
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
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	runXP(t, checkout, "status", "--reason", "Not needed", "2", "discarded")
	runXP(t, checkout, "create", "iteration", "Second")
	closed, err := workspace.CloseIteration(core.IterationClosing{Number: "1", Reason: "Spike 2 was not needed"})
	if err != nil {
		t.Fatal(err)
	}

	shown, stderr, status := runXP(t, checkout, "show", "iteration", "1")
	empty, _, _ := runXP(t, checkout, "show", "iteration", "--project", "feature-a", "2")
	_, unknown, unknownStatus := runXP(t, checkout, "show", "iteration", "9")

	want := "Iteration 1: First\nStatus: closed\nCreated: " + core.LocalTime(closed.CreatedAt) + "\nClosed: " + core.LocalTime(closed.ClosedAt) + ", ended\n" +
		"Reason: Spike 2 was not needed\nFile: " + closed.Path + "\n\n" +
		"NUMBER  TYPE   PRIORITY  STATUS     ESTIMATE  TITLE      NEEDS\n" +
		"1       story  normal    done       2         Story one\n" +
		"2       spike  normal    discarded  30min     Spike one\n"
	if shown != want || stderr != "" || status != 0 {
		t.Errorf("xp show iteration 1: printed %q, error output %q, exit status %d; want %q, nothing and 0", shown, stderr, status, want)
	}
	if want := "Status: open\n"; !strings.Contains(empty, want) || !strings.HasSuffix(empty, "\nThere is no story or spike in this iteration.\n") {
		t.Errorf("xp show iteration 2 printed %q, want it open and saying it has no story or spike", empty)
	}
	if want := `xp show: iteration 9 does not exist in project "feature-a"` + "\n"; unknown != want || unknownStatus != 1 {
		t.Errorf("xp show iteration 9: error output %q, exit status %d; want %q and 1", unknown, unknownStatus, want)
	}
}

func TestShowIterationDrawsTheTracksOfWhatIsOpenAndItsHelpSaysTheirLimits(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	for _, needs := range []string{"1", "", "1,3"} {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--depends-on", needs, "a")
	}

	mustRun(t, checkout, "status", "--by", "ana", "1", "in_progress")
	started, err := mustOpen(t, checkout).ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	shown := mustRun(t, checkout, "show", "iteration", "1")
	help := mustRun(t, checkout, "show", "iteration", "--help")

	want := "NUMBER  TYPE   PRIORITY  STATUS       ESTIMATE  TITLE      NEEDS\n" +
		"1       story  normal    in progress  2         Story one\n" +
		"3       story  normal    ready        -         a\n" +
		"2       story  normal    waiting      -         a          1\n" +
		"4       story  normal    waiting      -         a          1, 3\n" +
		"\nIn progress:\n  1  " + core.StartInWords("laptop", "ana", started.StartedAt) + "\n" +
		"\nTracks (what is after a \">\" waits for all that is right before it; what no line puts in sequence can go in parallel):\n  1 > 2\n  1, 3 > 4\n"
	if !strings.HasSuffix(shown, "\n\n"+want) {
		t.Errorf("xp show iteration 1 printed %q, want it to end with %q", shown, want)
	}
	if !strings.Contains(help, "A number in more than one line is the same item") {
		t.Errorf("xp show iteration --help printed %q, want the limits of the tracks", help)
	}
}
