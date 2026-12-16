package core_test

import (
	"reflect"
	"testing"

	core "github.com/br-arruda/xp-mcp-server/internal/newcore"
)

const deletedRefusal = `1 is the number of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`

func TestADeletedItemStaysInItsFileAndComesBackExactlyAsItWas(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"})
	before := files(t)

	deleted := deleteItem(t, workspace, "1")
	if deleted.Status != "deleted" || deleted.StatusBeforeDeletion != "in_progress" || deleted.DeletedAt == "" || deleted.Title != "Story" {
		t.Errorf("DeleteItem() = %+v, want it deleted with what brings it back", deleted)
	}
	recovered, err := workspace.RecoverItem(core.ItemRecovery{Number: "1", Status: "in_progress"})

	if err != nil || !reflect.DeepEqual(recovered, started) {
		t.Errorf("RecoverItem() = %+v, %v, want %+v", recovered, err, started)
	}
	checkSameFiles(t, before)
	if log := lastCommits(t, "2"); log != "sample it01: S001 recovered\nsample it01: S001 deleted\n" {
		t.Errorf("log = %q", log)
	}
}

func TestAnItemInAnyStatusIsDeletedAlsoInAClosedIterationButNotTwice(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Done")
	createStory(t, workspace, "1", "Discarded")
	createSpike(t, workspace, "2", "Pending")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "discarded", Reason: "Obsolete"})
	closeIteration(t, workspace, core.IterationClosing{Number: "1", Reason: "2 was obsolete"})

	for number, status := range map[string]string{"1": "done", "2": "discarded", "3": "pending"} {
		if deleted := deleteItem(t, workspace, number); deleted.StatusBeforeDeletion != status {
			t.Errorf("DeleteItem(%s) = %+v, want it %s before", number, deleted, status)
		}
	}
	checkRefused(t, "DeleteItem()", errorOf(workspace.DeleteItem(core.ItemName{Number: "3"})), "spike 3 is already deleted since ")
}

func TestADeletedItemIsNeitherReadNorWrittenNorAPlaceToMoveAnotherBefore(t *testing.T) {
	workspace := newProject(t)
	version := createStory(t, workspace, "1", "Deleted").Version
	other := createStory(t, workspace, "1", "Kept").Version
	deleteItem(t, workspace, "1")

	for call, err := range map[string]error{
		"ReadItem":         errorOf(workspace.ReadItem(core.ItemName{Number: "1"})),
		"ReadText":         errorOf(workspace.ReadText(core.ItemName{Number: "1"})),
		"ChangeText":       errorOf(workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "a"})),
		"ChangeItem":       errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: version, Fields: map[string]any{"title": "b"}})),
		"ChangeItemStatus": errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: "done"})),
		"a move of it":     errorOf(workspace.ChangeItemPosition(core.ItemMove{Number: "1", Version: version})),
		"a move before it": errorOf(workspace.ChangeItemPosition(core.ItemMove{Number: "2", Version: other, Before: "1"})),
	} {
		if err == nil || err.Error() != deletedRefusal {
			t.Errorf("%s error = %v, want %q", call, err, deletedRefusal)
		}
	}
}

func TestADeletedItemIsLeftOutOfTheListsTheirCountsAndWhatAClosingWaitsFor(t *testing.T) {
	workspace := newProject(t)
	for range 4 {
		createStory(t, workspace, "1", "Story")
	}
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "in_progress"})
	for _, number := range []string{"1", "2", "3", "4"} {
		deleteItem(t, workspace, number)
	}

	if first := readBacklog(t, workspace).Iterations[0]; len(first.Items) != 0 || first.DoneItems != 0 || first.DiscardedItems != 0 {
		t.Errorf("backlog = %+v, want nothing of the deleted ones", first)
	}
	if items, err := workspace.ReadItems(core.ItemFilter{}); err != nil || len(items.Items) != 0 {
		t.Errorf("ReadItems() = %+v, %v, want none", items, err)
	}
	if closed := closeIteration(t, workspace, core.IterationClosing{Number: "1"}); closed.Ending != "finished" {
		t.Errorf("CloseIteration() = %+v, want it finished", closed)
	}
}

func TestARecoveryThatContradictsTheIterationOrTheStatusTheItemHadIsRefused(t *testing.T) {
	workspace := newProject(t)
	for range 4 {
		createStory(t, workspace, "1", "Story")
	}
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "discarded", Reason: "Obsolete"})
	for _, number := range []string{"1", "3", "4"} {
		deleteItem(t, workspace, number)
	}
	recoverAs := func(number, status string) error {
		return errorOf(workspace.RecoverItem(core.ItemRecovery{Number: number, Status: status}))
	}

	checkRefused(t, "another status", recoverAs("1", "done"), "story 1 was pending when it was deleted, and it comes back only as pending")
	checkRefused(t, "not deleted", recoverAs("2", "done"), "story 2 is not deleted")
	finished := closeIteration(t, workspace, core.IterationClosing{Number: "1"})
	checkRefused(t, "open into closed", recoverAs("1", "pending"), "iteration 1 is closed since "+finished.ClosedAt, "a closed iteration never holds an open item")
	checkRefused(t, "discarded into finished", recoverAs("4", "discarded"), "iteration 1 closed as finished on "+finished.ClosedAt)
	if err := recoverAs("3", "done"); err != nil {
		t.Errorf("a done one into a closed iteration error = %v", err)
	}

	createStory(t, workspace, "2", "Story")
	changeStatus(t, workspace, core.StatusChange{Number: "5", Status: "discarded", Reason: "Obsolete"})
	closeIteration(t, workspace, core.IterationClosing{Number: "2", Reason: "5 was obsolete"})
	deleteItem(t, workspace, "5")
	if err := recoverAs("5", "discarded"); err != nil {
		t.Errorf("a discarded one into an iteration that ended error = %v", err)
	}
}

func TestTheDeletedItemsAreListedInTheOrderTheyWereDeletedAndEachIsReadWhole(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Kept")
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "2", "Spike")
	spike := deleteItem(t, workspace, "3")
	story := deleteItem(t, workspace, "2")

	listed, err := workspace.ReadDeletedItems("", "")
	want := core.DeletedItems{Project: "sample", Items: []core.DeletedItem{
		{Type: "spike", Number: 3, Iteration: 2, Title: "Spike", StatusBeforeDeletion: "pending", DeletedAt: spike.DeletedAt},
		{Type: "story", Number: 2, Iteration: 1, Title: "Story", StatusBeforeDeletion: "pending", DeletedAt: story.DeletedAt},
	}}
	if err != nil || !reflect.DeepEqual(listed, want) {
		t.Errorf("ReadDeletedItems() = %+v, %v, want %+v", listed, err, want)
	}
	if spikes, err := workspace.ReadDeletedItems("", "spike"); err != nil || len(spikes.Items) != 1 || spikes.Items[0].Number != 3 {
		t.Errorf("ReadDeletedItems() of the spikes = %+v, %v, want only 3", spikes, err)
	}
	if read, err := workspace.ReadDeletedItem(core.ItemName{Number: "2"}); err != nil || !reflect.DeepEqual(read, story) {
		t.Errorf("ReadDeletedItem() = %+v, %v, want %+v", read, err, story)
	}
	checkRefused(t, "ReadDeletedItem()", errorOf(workspace.ReadDeletedItem(core.ItemName{Number: "1"})), "story 1 is not deleted")
}
