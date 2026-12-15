package core_test

import (
	"encoding/json"
	"reflect"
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

func TestRecoveringAnItemWithTheStatusItHadReturnsItExactlyAsItWas(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Back", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "in_progress", By: "agent 7"})
	database := databaseOf(home, "feature-a")
	before := everyRecord(t, database)
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}

	recovered, err := workspace.RecoverItem(core.ItemRecovery{Label: "3", Status: "in_progress"})

	if err != nil || !reflect.DeepEqual(recovered, started) {
		t.Errorf("RecoverItem() = %+v, %v; want %+v", recovered, err, started)
	}
	if after := everyRecord(t, database); !reflect.DeepEqual(after, before) {
		t.Errorf("records after the recovery = %v, want them as before the deletion: %v", after, before)
	}
	if items := readBacklog(t, workspace, "").Iterations[0].Items; len(items) != 1 || items[0].Label != "3" {
		t.Errorf("ReadBacklog() items = %+v, want the recovered story back", items)
	}
}

func TestRecoveringIsRefusedWithAnotherStatusIntoAClosedIterationWhileOpenOrWhenNotDeleted(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Pending", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Kept", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done"})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "1"}); err != nil {
		t.Fatal(err)
	}

	_, otherStatus := workspace.RecoverItem(core.ItemRecovery{Label: "1", Status: "done"})
	if _, err := workspace.CloseIteration(core.IterationClosing{Label: "1"}); err != nil {
		t.Fatal(err)
	}
	_, closedIteration := workspace.RecoverItem(core.ItemRecovery{Label: "1", Status: "pending"})
	_, notDeleted := workspace.RecoverItem(core.ItemRecovery{Label: "2", Status: "done"})

	for _, refusal := range []struct {
		err  error
		want string
	}{
		{otherStatus, `story "1" was pending when it was deleted, and it comes back only as pending; ` +
			`"xp status" changes its status after the recovery, under the usual rules`},
		{closedIteration, `iteration "1" is closed since `},
		{notDeleted, `story "2" is not deleted`},
	} {
		if refusal.err == nil || !strings.HasPrefix(refusal.err.Error(), refusal.want) {
			t.Errorf("RecoverItem() error = %v, want one starting with %q", refusal.err, refusal.want)
		}
	}
	if closedIteration != nil && !strings.HasSuffix(closedIteration.Error(), "; a closed iteration never holds an open item") {
		t.Errorf("RecoverItem() into a closed iteration error = %v, want it to say a closed iteration never holds an open item", closedIteration)
	}
}

func TestADiscardedItemComesBackOnlyIntoAnIterationThatEndedAndADoneOneIntoAnyClosedIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "Finished"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Ended"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Discarded", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "3", Title: "Discarded", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "discarded", Reason: "Obsolete"})
	for _, label := range []string{"1", "2", "3"} {
		if _, err := workspace.DeleteItem(core.ItemLabels{Label: label}); err != nil {
			t.Fatal(err)
		}
	}
	finished, err := workspace.CloseIteration(core.IterationClosing{Label: "1"})
	if err != nil || finished.Ending != "finished" {
		t.Fatalf("CloseIteration(1) = %+v, %v; want it finished", finished, err)
	}
	if _, err := workspace.RecoverItem(core.ItemRecovery{Label: "3", Status: "discarded"}); err != nil {
		t.Fatal(err)
	}
	if ended, err := workspace.CloseIteration(core.IterationClosing{Label: "2", Reason: "Story 3 was obsolete"}); err != nil || ended.Ending != "ended" {
		t.Fatalf("CloseIteration(2) = %+v, %v; want it ended", ended, err)
	}
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}

	_, discardedIntoFinished := workspace.RecoverItem(core.ItemRecovery{Label: "1", Status: "discarded"})
	done, doneIntoFinished := workspace.RecoverItem(core.ItemRecovery{Label: "2", Status: "done"})
	discarded, discardedIntoEnded := workspace.RecoverItem(core.ItemRecovery{Label: "3", Status: "discarded"})

	want := `iteration "1" closed as finished on ` + finished.ClosedAt + `; a discarded item would contradict it`
	if discardedIntoFinished == nil || discardedIntoFinished.Error() != want {
		t.Errorf("RecoverItem() of a discarded story into a finished iteration error = %v, want %q", discardedIntoFinished, want)
	}
	if doneIntoFinished != nil || done.Status != "done" {
		t.Errorf("RecoverItem() of a done story into a finished iteration = %+v, %v; want it done", done, doneIntoFinished)
	}
	if discardedIntoEnded != nil || discarded.Status != "discarded" {
		t.Errorf("RecoverItem() of a discarded story into an ended iteration = %+v, %v; want it discarded", discarded, discardedIntoEnded)
	}
}

func TestTheDeletedItemsOfAProjectAreListedAndEachIsReadWhole(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Kept", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Done", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "2", Label: "S1", Title: "Pending", Document: timeBoxed()})
	done := changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done"})
	deletedStory, err := workspace.DeleteItem(core.ItemLabels{Label: "2"})
	if err != nil {
		t.Fatal(err)
	}
	deletedSpike, err := workspace.DeleteItem(core.ItemLabels{Label: "S1"})
	if err != nil {
		t.Fatal(err)
	}

	listed, err := workspace.ReadDeletedItems("", "")
	if err != nil {
		t.Fatalf("ReadDeletedItems() error = %v", err)
	}
	spikes, err := workspace.ReadDeletedItems("", "spike")
	if err != nil {
		t.Fatalf("ReadDeletedItems() of the spikes error = %v", err)
	}
	read, err := workspace.ReadDeletedItem(core.ItemLabels{Label: "2"})
	if err != nil {
		t.Fatalf("ReadDeletedItem() error = %v", err)
	}
	_, notDeleted := workspace.ReadDeletedItem(core.ItemLabels{Label: "1"})

	want := core.DeletedItems{Project: "feature-a", Items: []core.DeletedItem{
		{Type: "story", Label: "2", Iteration: "1", Title: "Done", StatusBeforeDeletion: "done", DeletedAt: deletedStory.DeletedAt},
		{Type: "spike", Label: "S1", Iteration: "2", Title: "Pending", StatusBeforeDeletion: "pending", DeletedAt: deletedSpike.DeletedAt},
	}}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("ReadDeletedItems() = %+v, want %+v", listed, want)
	}
	if len(spikes.Items) != 1 || spikes.Items[0].Label != "S1" {
		t.Errorf("ReadDeletedItems() of the spikes = %+v, want only S1", spikes)
	}
	if read.Status != "deleted" || read.StatusBeforeDeletion != "done" || read.ClosedAt != done.ClosedAt ||
		!reflect.DeepEqual(read.Document, done.Document) {
		t.Errorf("ReadDeletedItem() = %+v, want the story whole, deleted, done before", read)
	}
	if want := `story "1" is not deleted`; notDeleted == nil || notDeleted.Error() != want {
		t.Errorf("ReadDeletedItem() of a story not deleted error = %v, want %q", notDeleted, want)
	}
}
