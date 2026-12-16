package core_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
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
	iterations, iterationsErr := workspace.ReadIterations("", "")
	first, firstErr := workspace.ReadIteration("", "1")
	second, secondErr := workspace.ReadIteration("", "2")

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
			return errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: item.Version, Status: "done"}))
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
