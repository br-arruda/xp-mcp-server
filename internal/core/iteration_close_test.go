package core_test

import (
	"errors"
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

func TestAnIterationWithADiscardedItemClosesEndedOnlyWithTheReasonWhichIsKeptAndAnswered(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Dropped", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "discarded", Reason: "Obsolete"})

	_, refused := workspace.CloseIteration(core.IterationClosing{Label: "1"})
	reason := "Story 2 was not delivered: the format it exported is no longer used."
	closed, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: reason})

	want := `closing an iteration with a discarded item needs the argument "reason"`
	if refused == nil || !strings.Contains(refused.Error(), want) {
		t.Errorf("CloseIteration() without a reason error = %v, want one containing %q", refused, want)
	}
	if err != nil || closed.Status != "closed" || closed.Ending != "ended" || closed.Reason != reason || closed.ClosedAt == "" {
		t.Errorf("CloseIteration() with a reason = %+v, %v; want it closed, ended, with the reason and the date", closed, err)
	}
	stored := storedRecords(t, databaseOf(home, "feature-a"), "iteration")
	if wantDocument := `{"ending":"ended","reason":"` + reason + `"}`; len(stored) != 1 || stored[0].Document != wantDocument {
		t.Errorf("stored iteration %+v, want the document %s", stored, wantDocument)
	}
}

func TestAReasonToCloseAnIterationWithNothingDiscardedIsRefusedAndTheIterationStaysOpen(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "Delivered"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})

	_, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Nothing to say"})

	want := core.ArgumentError{Argument: "reason", After: " applies only to closing an iteration with a discarded item"}
	var refused core.ArgumentError
	if !errors.As(err, &refused) || refused != want {
		t.Errorf("CloseIteration() with a reason and nothing discarded error = %v, want %v", err, want)
	}
	if backlog := readBacklog(t, workspace, ""); len(backlog.Iterations) != 1 || backlog.ClosedIterations != 0 {
		t.Errorf("ReadBacklog() = %+v, want the iteration still open", backlog)
	}
}

func TestClosingAClosedIterationIsRefusedSayingSinceWhenAndKeepsItAsItWas(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	closed, err := workspace.CloseIteration(core.IterationClosing{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}
	before := storedRecords(t, databaseOf(home, "feature-a"), "iteration")

	_, err = workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Again"})

	want := `iteration "1" is closed since ` + closed.ClosedAt + "; a closed iteration never reopens"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("CloseIteration() again error = %v, want one containing %q", err, want)
	}
	if after := storedRecords(t, databaseOf(home, "feature-a"), "iteration"); !reflect.DeepEqual(after, before) {
		t.Errorf("stored iteration after the refusal = %+v, want it as before, %+v", after, before)
	}
}

func TestNoStoryOrSpikeIsCreatedInAClosedIterationAndItsItemsAreStillRead(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	done := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	done = changeStatus(t, workspace, core.StatusChange{Label: "1", Version: done.Version, Status: "done"})
	closed, err := workspace.CloseIteration(core.IterationClosing{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}

	_, story := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "2", Title: "Late", Document: criteria()})
	_, spike := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "S1", Title: "Late", Document: timeBoxed()})

	want := `iteration "1" is closed since ` + closed.ClosedAt + "; a story or spike goes only to an open iteration"
	for _, err := range []error{story, spike} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("creation in the closed iteration error = %v, want one containing %q", err, want)
		}
	}
	database := databaseOf(home, "feature-a")
	if stories, spikes := storedRecords(t, database, "story"), storedRecords(t, database, "spike"); len(stories) != 1 || len(spikes) != 0 {
		t.Errorf("stored stories %+v and spikes %+v, want only the done story", stories, spikes)
	}
	if read := readItem(t, workspace, "1"); !reflect.DeepEqual(read, done) {
		t.Errorf("ReadItem() of the item of the closed iteration = %+v, want %+v", read, done)
	}
}

func TestTheBacklogLeavesOutAClosedIterationAndCountsTheClosedOnes(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	for _, label := range []string{"1", "2", "3"} {
		createIteration(t, workspace, core.NewIteration{Label: label, Title: "Iteration " + label})
	}
	opened := readBacklog(t, workspace, "")
	for _, label := range []string{"1", "3"} {
		if _, err := workspace.CloseIteration(core.IterationClosing{Label: label}); err != nil {
			t.Fatal(err)
		}
	}

	backlog := readBacklog(t, workspace, "")

	if opened.ClosedIterations != 0 || backlog.ClosedIterations != 2 ||
		len(backlog.Iterations) != 1 || backlog.Iterations[0].Label != "2" {
		t.Errorf("backlog before the closings = %+v and after = %+v, want 0 closed and then only iteration 2 with 2 closed",
			opened, backlog)
	}
}
