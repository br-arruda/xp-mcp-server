package core_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheIterationsOfAProjectAreListedOpenAndClosedWithHowManyItemsEachHasInEachStatus(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	second := createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Discarded", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Deleted", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "4", Title: "Pending", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "2", Label: "S1", Title: "Started", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "in_progress"})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}
	first, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Story 2 was obsolete"})
	if err != nil {
		t.Fatal(err)
	}

	all := readIterations(t, workspace, "")
	closed := readIterations(t, workspace, "closed")
	open := readIterations(t, workspace, "open")
	_, unknown := workspace.ReadIterations("", "finished")

	wantFirst := core.ListedIteration{Iteration: first, DoneItems: 1, DiscardedItems: 1}
	wantSecond := core.ListedIteration{Iteration: second, PendingItems: 1, InProgressItems: 1}
	if want := (core.Iterations{Project: "feature-a", Iterations: []core.ListedIteration{wantFirst, wantSecond}}); !reflect.DeepEqual(all, want) {
		t.Errorf("ReadIterations() = %+v, want %+v", all, want)
	}
	if len(closed.Iterations) != 1 || closed.Iterations[0].Label != "1" || len(open.Iterations) != 1 || open.Iterations[0].Label != "2" {
		t.Errorf("ReadIterations() closed = %+v and open = %+v, want only 1 and only 2", closed, open)
	}
	if want := `unknown iteration status "finished"; use one of "open", "closed"`; unknown == nil || unknown.Error() != want {
		t.Errorf("ReadIterations() with an unknown status error = %v, want %q", unknown, want)
	}
}

func readIterations(t *testing.T, workspace core.Workspace, status string) core.Iterations {
	t.Helper()
	iterations, err := workspace.ReadIterations("", status)
	if err != nil {
		t.Fatalf("ReadIterations() error = %v", err)
	}
	return iterations
}
