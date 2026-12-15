package core_test

import (
	"reflect"
	"strings"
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

func TestAPendingItemGoesToAnotherIterationBeforeOneOfItsItemsOrToItsEnd(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	for _, label := range []string{"1", "2", "3"} {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Story " + label, Document: criteria()})
	}
	for _, label := range []string{"4", "5"} {
		createStory(t, workspace, core.NewItem{Iteration: "2", Label: label, Title: "Story " + label, Document: criteria()})
	}

	moved := moveItem(t, workspace, core.ItemMove{Label: "2", Iteration: "2", Before: "5"})
	moveItem(t, workspace, core.ItemMove{Label: "1", Iteration: "2"})

	if moved.Iteration != "2" {
		t.Errorf("ChangeItemPosition() = %+v, want it in iteration 2", moved)
	}
	if want := map[string][]string{"1": {"3"}, "2": {"4", "2", "5", "1"}}; !reflect.DeepEqual(openLabels(t, workspace), want) {
		t.Errorf("backlog after the moves = %v, want %v", openLabels(t, workspace), want)
	}
}

func TestAMoveFromAStaleVersionIsRefusedWithTheCurrentItemAndChangesNoOrder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	seen := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story 1", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Story 2", Document: criteria()})
	current, err := workspace.ChangeItem(core.ItemChange{Label: "1", Version: seen.Version, Title: "Renamed"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = workspace.ChangeItemPosition(core.ItemMove{Label: "1", Version: seen.Version})

	for _, part := range []string{`story "1" changed since version ` + seen.Version + " was read", `"version":"` + current.Version + `"`} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("ChangeItemPosition() from a stale version error = %v, want one containing %q", err, part)
		}
	}
	if order := openLabels(t, workspace); !reflect.DeepEqual(order, map[string][]string{"1": {"1", "2"}}) {
		t.Errorf("backlog after a refused move = %v, want the order of before", order)
	}
}

func TestMovingAnItemLeavesTheVersionsOtherCallersReadOfTheItemsAroundItValid(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	for _, label := range []string{"1", "2", "3"} {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Story " + label, Document: criteria()})
	}
	neighbour := readItem(t, workspace, "2")

	moveItem(t, workspace, core.ItemMove{Label: "3", Before: "1"})
	edited, err := workspace.ChangeItem(core.ItemChange{Label: "2", Version: neighbour.Version, Title: "Edited after the move"})

	if err != nil || edited.Title != "Edited after the move" {
		t.Errorf("ChangeItem() of a neighbour from the version read before the move = %+v, %v; want it edited", edited, err)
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
