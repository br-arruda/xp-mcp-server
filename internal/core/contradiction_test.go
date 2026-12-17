package core_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Iteration 1 is closed by hand with story 1 pending and story 2 done with no date; iteration 2 has story 3.
func contradictoryProject(t *testing.T) (workspace core.Workspace, open, noDate string) {
	t.Helper()
	workspace = newProject(t)
	createStory(t, workspace, "1", "Left open")
	createStory(t, workspace, "1", "Done")
	createStory(t, workspace, "2", "Right")
	replaceByHand(t, "sample/it01/iteration.md", "status: open", "status: closed\nending: finished")
	replaceByHand(t, "sample/it01/S002.md", "status: pending", "status: done")
	return workspace,
		pathOf("sample/it01/S001.md") + ": the story is pending, but iteration 1 is closed; finish it, discard it or move it to an open iteration, " +
			"or open the iteration again in its file",
		pathOf("sample/it01/S002.md") + `: the story is done, but has no date in the field "closed_at"; write when it was done, such as 2026-01-31`
}

func TestEveryReadingPointsToWhatContradictsInTheRecords(t *testing.T) {
	workspace, open, noDate := contradictoryProject(t)

	backlog := readBacklog(t, workspace)
	items, itemsErr := workspace.ReadItems(core.ItemFilter{})
	iterations, iterationsErr := workspace.ReadIterations(core.IterationFilter{})
	first, firstErr := workspace.ReadIteration("", "1", "")
	second, secondErr := workspace.ReadIteration("", "2", "")

	for _, err := range []error{itemsErr, iterationsErr, firstErr, secondErr} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for reading, got := range map[string][]string{
		"ReadBacklog": backlog.Problems, "ReadItems": items.Problems, "ReadIterations": iterations.Problems, "ReadIteration(1)": first.Problems,
	} {
		if want := []string{open, noDate}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s has the problems %q, want %q", reading, got, want)
		}
	}
	if len(second.Problems) != 0 {
		t.Errorf("ReadIteration(2) has the problems %q, want none of the other", second.Problems)
	}
	if got := readItem(t, workspace, "1").Problems; !reflect.DeepEqual(got, []string{open}) {
		t.Errorf("ReadItem(1) has the problems %q, want only its own", got)
	}
}

func TestAnItemThatContradictsIsWrittenAsAnyOtherSoThatItCanBeCorrected(t *testing.T) {
	for name, correct := range map[string]func(core.Workspace) error{
		"moving it": func(workspace core.Workspace) error {
			item, err := workspace.ReadItem(core.ItemName{Number: "1"})
			if err != nil {
				return err
			}
			return errorOf(workspace.MoveItem(core.ItemMove{Number: "1", Version: item.Version, Iteration: "2"}))
		},
		"finishing it": func(workspace core.Workspace) error {
			item, err := workspace.ReadItem(core.ItemName{Number: "1"})
			if err != nil {
				return err
			}
			return errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: item.Version, Status: "done", Decisions: "none", Result: "It is kept."}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			workspace, _, noDate := contradictoryProject(t)

			if err := correct(workspace); err != nil {
				t.Fatal(err)
			}

			if got := readBacklog(t, workspace).Problems; !reflect.DeepEqual(got, []string{noDate}) {
				t.Errorf("the problems left are %q, want only %q", got, noDate)
			}
			if log := lastCommits(t, "2"); !strings.Contains(log, "S002, iteration.md changed by hand") {
				t.Errorf("log = %q, want the change by hand committed, and not held back", log)
			}
		})
	}
}

func TestAnIterationWithADoneItemWithNoDateIsClosed(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Done")
	replaceByHand(t, "sample/it01/S001.md", "status: pending", "status: done")

	closeIteration(t, workspace, core.IterationClosing{Number: "1"})
}

func TestTheListsMarkTheItemThatHasSomethingToCorrect(t *testing.T) {
	workspace, _, _ := contradictoryProject(t)
	createStory(t, workspace, "2", "Broken")
	replaceByHand(t, "sample/it02/S004.md", "status: pending", "status: waiting")
	createStory(t, workspace, "2", "Twice")
	writeByHand(t, "sample/it02/K005/README.md", files(t)["acme/repo/sample/it02/S005.md"])

	items, err := workspace.ReadItems(core.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}

	marked := map[string]bool{}
	for _, item := range items.Items {
		marked[item.Type+" "+item.Title] = item.ToCorrect
	}
	want := map[string]bool{
		"story Left open": true, "story Done": true, "story Right": false, "story Broken": true, "story Twice": true, "spike Twice": true,
	}
	if !reflect.DeepEqual(marked, want) {
		t.Errorf("marked = %v, want %v", marked, want)
	}
	for _, item := range readBacklog(t, workspace).Iterations[0].Items() {
		if want := item.Title != "Right"; item.ToCorrect != want {
			t.Errorf("%q in the backlog is marked %t, want %t", item.Title, item.ToCorrect, want)
		}
	}
}

func TestAFolderWithNoRecordIsKeptOutOfTheRecordsAndWaitsForTheMergeThatIsOpen(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "Probe")
	writeByHand(t, "sample/it01/K001/code.py", "mine")
	if err := os.Remove(pathOf("sample/it01/K001/README.md")); err != nil {
		t.Fatal(err)
	}
	says := "the file does not exist; create it, or move the folder, with all that is in it, out of the records"
	for _, before := range []string{"", "a merge of the records is open, so conclude it with xp sync first; if this is still so then, "} {
		if before != "" {
			gittest.WriteFile(t, filepath.Join(repository(), ".git", "MERGE_HEAD"), "")
		}
		check, err := workspace.Check("")
		if want := pathOf("sample/it01/K001/README.md") + ": " + before + says; err != nil || len(check.Problems) != 1 || check.Problems[0] != want {
			t.Errorf("Check() = %q (%v), want %q", check.Problems, err, want)
		}
	}
}
