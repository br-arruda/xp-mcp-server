package core_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const lockedRefusal = `"3" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`

func TestDeletingAnItemMarksItDeletedKeepingItsStatusAndWhenItWasDeletedAndRemovesNothing(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Unwanted", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "in_progress"})
	database := databaseOf(home, "feature-a")
	before := storedRecords(t, database, "story")[0]

	deleted, err := workspace.DeleteItem(core.ItemLabels{Label: "3"})
	if err != nil {
		t.Fatalf("DeleteItem() error = %v", err)
	}

	if deleted.Status != "deleted" || deleted.StatusBeforeDeletion != "in_progress" || deleted.DeletedAt == "" ||
		deleted.Title != "Unwanted" || deleted.StartedAt != started.StartedAt {
		t.Errorf("DeleteItem() = %+v, want it deleted, in progress before, with its date of deletion", deleted)
	}
	stored := storedRecords(t, database, "story")
	var document map[string]any
	if err := json.Unmarshal([]byte(stored[0].Document), &document); err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].Status != "deleted" || stored[0].Title != before.Title || stored[0].Position != before.Position ||
		document["status_before_deletion"] != "in_progress" || document["deleted_at"] != deleted.DeletedAt {
		t.Errorf("stored stories = %+v, want the story still there, deleted, keeping its status and date of deletion", stored)
	}
	if _, err := workspace.ReadItem(core.ItemLabels{Label: "3"}); err == nil || err.Error() != lockedRefusal {
		t.Errorf("ReadItem() of a deleted story error = %v, want %q", err, lockedRefusal)
	}
}

func TestAnItemInAnyStatusIsDeletedInAnOpenOrAClosedIterationButNotTwice(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Discarded", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "2", Label: "S1", Title: "Pending", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "discarded", Reason: "Obsolete"})
	if _, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Story 2 was obsolete"}); err != nil {
		t.Fatal(err)
	}

	for label, status := range map[string]string{"1": "done", "2": "discarded", "S1": "pending"} {
		deleted, err := workspace.DeleteItem(core.ItemLabels{Label: label})
		if err != nil || deleted.StatusBeforeDeletion != status {
			t.Errorf("DeleteItem(%s) = %+v, %v; want it deleted, %s before", label, deleted, err, status)
		}
	}
	_, err := workspace.DeleteItem(core.ItemLabels{Label: "S1"})
	if err == nil || !strings.HasPrefix(err.Error(), `spike "S1" is already deleted since `) {
		t.Errorf("DeleteItem() of a deleted spike error = %v, want one saying it is already deleted", err)
	}
}

func TestADeletedItemIsNeitherChangedNorMovedNorAPlaceToMoveAnotherBefore(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Deleted", Document: criteria()})
	other := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "4", Title: "Kept", Document: criteria()})
	read := readItem(t, workspace, "3")
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}

	for name, act := range map[string]func() error{
		"ChangeItem": func() error {
			_, err := workspace.ChangeItem(core.ItemChange{Label: "3", Version: read.Version, Title: "Renamed"})
			return err
		},
		"ChangeItemStatus": func() error {
			_, err := workspace.ChangeItemStatus(core.StatusChange{Label: "3", Version: read.Version, Status: "done"})
			return err
		},
		"ChangeItemPosition of the deleted item": func() error {
			_, err := workspace.ChangeItemPosition(core.ItemMove{Label: "3", Version: read.Version})
			return err
		},
		"ChangeItemPosition before the deleted item": func() error {
			_, err := workspace.ChangeItemPosition(core.ItemMove{Label: "4", Version: other.Version, Before: "3"})
			return err
		},
	} {
		if err := act(); err == nil || err.Error() != lockedRefusal {
			t.Errorf("%s error = %v, want %q", name, err, lockedRefusal)
		}
	}
}

func TestADeletedItemIsLeftOutOfTheBacklogItsCountsAndWhatAClosingWaitsFor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Pending", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Discarded", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Started", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "in_progress"})
	for _, label := range []string{"1", "2", "3", "S1"} {
		if _, err := workspace.DeleteItem(core.ItemLabels{Label: label}); err != nil {
			t.Fatal(err)
		}
	}

	backlog := readBacklog(t, workspace, "")
	closed, err := workspace.CloseIteration(core.IterationClosing{Label: "1"})

	if iteration := backlog.Iterations[0]; len(iteration.Items) != 0 || iteration.DoneItems != 0 || iteration.DiscardedItems != 0 {
		t.Errorf("ReadBacklog() iteration = %+v, want no item and nothing counted", iteration)
	}
	if err != nil || closed.Ending != "finished" {
		t.Errorf("CloseIteration() = %+v, %v; want it finished, with no open item stopping it and no reason needed", closed, err)
	}
}

func TestTheLabelOfADeletedItemStaysTaken(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Deleted", Document: criteria()})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}

	_, storyErr := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "3", Title: "Again", Document: criteria()})
	_, spikeErr := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "3", Title: "Again", Document: timeBoxed()})

	for _, err := range []error{storyErr, spikeErr} {
		if err == nil || err.Error() != lockedRefusal {
			t.Errorf("creating an item with the label of a deleted one: error = %v, want %q", err, lockedRefusal)
		}
	}
}
