package core_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAnItemGoesBeforeAnotherOfItsIterationOrToItsEndAndTheBacklogShowsTheNewOrder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	for _, label := range []string{"1", "2", "3"} {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Story " + label, Document: criteria()})
	}
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})

	moved := moveItem(t, workspace, core.ItemMove{Label: "S1", Before: "2"})
	backlogAfterBefore := openLabels(t, workspace)
	moveItem(t, workspace, core.ItemMove{Label: "1"})
	backlogAfterEnd := openLabels(t, workspace)

	if moved.Label != "S1" || moved.Iteration != "1" {
		t.Errorf("ChangeItemPosition() = %+v, want spike S1 in iteration 1", moved)
	}
	if want := map[string][]string{"1": {"1", "S1", "2", "3"}}; !reflect.DeepEqual(backlogAfterBefore, want) {
		t.Errorf("backlog after S1 goes before 2 = %v, want %v", backlogAfterBefore, want)
	}
	if want := map[string][]string{"1": {"S1", "2", "3", "1"}}; !reflect.DeepEqual(backlogAfterEnd, want) {
		t.Errorf("backlog after 1 goes to the end = %v, want %v", backlogAfterEnd, want)
	}
}

func moveItem(t *testing.T, workspace core.Workspace, move core.ItemMove) core.Item {
	t.Helper()
	if move.Version == "" {
		move.Version = readItem(t, workspace, move.Label).Version
	}
	item, err := workspace.ChangeItemPosition(move)
	if err != nil {
		t.Fatalf("ChangeItemPosition() error = %v", err)
	}
	return item
}

func openLabels(t *testing.T, workspace core.Workspace) map[string][]string {
	t.Helper()
	labels := map[string][]string{}
	for _, iteration := range readBacklog(t, workspace, "").Iterations {
		labels[iteration.Label] = []string{}
		for _, item := range iteration.Items {
			labels[iteration.Label] = append(labels[iteration.Label], item.Label)
		}
	}
	return labels
}
