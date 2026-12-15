package core_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAnIterationWhoseItemsAreAllDoneOrThatHasNoneClosesFinished(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	delivered := createIteration(t, workspace, core.NewIteration{Label: "1", Title: "Delivered"})
	empty := createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Empty"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "done", Discovery: "It works."})

	for _, opened := range []core.Iteration{delivered, empty} {
		closed, err := workspace.CloseIteration(core.IterationClosing{Label: opened.Label})
		if err != nil {
			t.Fatalf("CloseIteration(%q) error = %v", opened.Label, err)
		}

		want := opened
		want.Status, want.Ending, want.ClosedAt = "closed", "finished", closed.ClosedAt
		if closed != want {
			t.Errorf("CloseIteration(%q) = %+v, want %+v", opened.Label, closed, want)
		}
		if _, err := time.Parse(time.RFC3339Nano, closed.ClosedAt); err != nil {
			t.Errorf("closed at %q is not a date: %v", closed.ClosedAt, err)
		}
	}
	for _, stored := range storedRecords(t, databaseOf(home, "feature-a"), "iteration") {
		if stored.Status != "closed" || stored.Document != `{"ending":"finished"}` {
			t.Errorf("stored iteration %+v, want it closed and finished", stored)
		}
	}
}

func TestAnIterationWithAPendingOrInProgressItemIsNotClosedAndTheRefusalNamesEachWithItsStatus(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Pending", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Started", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "in_progress"})
	before := storedRecords(t, databaseOf(home, "feature-a"), "iteration")

	_, err := workspace.CloseIteration(core.IterationClosing{Label: "1"})

	want := `iteration "1" still has open items: story "2" (pending), spike "S1" (in_progress)`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("CloseIteration() error = %v, want one containing %q", err, want)
	}
	if after := storedRecords(t, databaseOf(home, "feature-a"), "iteration"); !reflect.DeepEqual(after, before) {
		t.Errorf("stored iteration after the refusal = %+v, want it as before, %+v", after, before)
	}
}
