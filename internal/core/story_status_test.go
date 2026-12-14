package core_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestStartingAPendingStoryRecordsWhenItStarted(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	created := createStory(t, workspace, core.NewStory{Iteration: "1", Label: "3", Title: "Started", Document: criteria()})

	story, err := workspace.ChangeStoryStatus(core.StatusChange{Iteration: "1", Label: "3", Status: "in_progress"})
	if err != nil {
		t.Fatalf("ChangeStoryStatus() error = %v", err)
	}

	if story.StartedAt == "" || story.UpdatedAt != story.StartedAt || story.ClosedAt != "" {
		t.Errorf("ChangeStoryStatus() = %+v, want a start date equal to the date of last update and no closing date", story)
	}
	want := created
	want.Status, want.UpdatedAt, want.StartedAt = "in_progress", story.UpdatedAt, story.StartedAt
	if !reflect.DeepEqual(story, want) {
		t.Errorf("ChangeStoryStatus() = %+v, want %+v", story, want)
	}
	if read := readStory(t, workspace, "1", "3"); !reflect.DeepEqual(read, story) {
		t.Errorf("ReadStory() = %+v, want %+v", read, story)
	}
	database := databaseOf(home, "feature-a")
	var stored map[string]any
	if err := json.Unmarshal([]byte(storedRecords(t, database, "story")[0].Document), &stored); err != nil || stored["started_at"] != story.StartedAt {
		t.Errorf("stored document = %v (%v), want the start date in it", stored, err)
	}
}

func TestWhoStartedAStoryIsRemovedWhenItReturnsToPendingAndKeptWhenItIsDone(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "1", Title: "Returned", Document: criteria()})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "2", Title: "Finished", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "1", Status: "in_progress", By: "agent 7"})
	changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "2", Status: "in_progress", By: "agent 8"})

	returned := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "1", Status: "pending"})
	done := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "2", Status: "done", By: "agent 9"})

	if returned.StartedBy != "" || returned.StartedAt != "" {
		t.Errorf("story returned to pending = %+v, want it without who started it nor its start date", returned)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(storedRecords(t, databaseOf(home, "feature-a"), "story")[0].Document), &stored); err != nil ||
		!reflect.DeepEqual(stored, criteria()) {
		t.Errorf("stored document = %v (%v), want %v", stored, err, criteria())
	}
	if done.StartedBy != "agent 8" || done.StartedAt == "" {
		t.Errorf("story done = %+v, want it still started by \"agent 8\"", done)
	}
}

func TestStartingAStoryWithWhoTakesItRecordsThemWithTheStartDate(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "3", Title: "Taken", Document: criteria()})

	story := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "3", Status: "in_progress", By: "agent 7"})

	if story.StartedBy != "agent 7" || story.StartedAt == "" || !reflect.DeepEqual(story.Document, criteria()) {
		t.Errorf("ChangeStoryStatus() = %+v, want it started by \"agent 7\" with the document as created", story)
	}
	if read := readStory(t, workspace, "1", "3"); !reflect.DeepEqual(read, story) {
		t.Errorf("ReadStory() = %+v, want %+v", read, story)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(storedRecords(t, databaseOf(home, "feature-a"), "story")[0].Document), &stored); err != nil ||
		stored["started_by"] != "agent 7" {
		t.Errorf("stored document = %v (%v), want who started it in it", stored, err)
	}
}

func readStory(t *testing.T, workspace core.Workspace, iteration, label string) core.Story {
	t.Helper()
	story, err := workspace.ReadStory(core.StoryLabels{Iteration: iteration, Label: label})
	if err != nil {
		t.Fatalf("ReadStory() error = %v", err)
	}
	return story
}

func TestReturningAStartedStoryToPendingRemovesItsStartDate(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "3", Title: "Returned", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "3", Status: "in_progress"})

	story := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "3", Status: "pending"})

	if story.Status != "pending" || story.StartedAt != "" || story.ClosedAt != "" || story.UpdatedAt < started.UpdatedAt {
		t.Errorf("ChangeStoryStatus() = %+v, want it pending, without a start date, updated after %s", story, started.UpdatedAt)
	}
	database := databaseOf(home, "feature-a")
	var stored map[string]any
	if err := json.Unmarshal([]byte(storedRecords(t, database, "story")[0].Document), &stored); err != nil || !reflect.DeepEqual(stored, criteria()) {
		t.Errorf("stored document = %v (%v), want %v", stored, err, criteria())
	}
}

func changeStatus(t *testing.T, workspace core.Workspace, change core.StatusChange) core.Story {
	t.Helper()
	story, err := workspace.ChangeStoryStatus(change)
	if err != nil {
		t.Fatalf("ChangeStoryStatus() error = %v", err)
	}
	return story
}

func TestAStoryDoneFromPendingOrInProgressRecordsItsClosingDate(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "1", Title: "Never started", Document: criteria()})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "2", Title: "Started", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "2", Status: "in_progress"})

	fromPending := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "1", Status: "done"})
	fromInProgress := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "2", Status: "done"})

	for _, story := range []core.Story{fromPending, fromInProgress} {
		if story.Status != "done" || story.ClosedAt == "" || story.UpdatedAt != story.ClosedAt {
			t.Errorf("ChangeStoryStatus() = %+v, want it done with a closing date equal to the date of last update", story)
		}
	}
	if fromPending.StartedAt != "" || fromInProgress.StartedAt != started.StartedAt {
		t.Errorf("start dates = %q and %q, want none and %q", fromPending.StartedAt, fromInProgress.StartedAt, started.StartedAt)
	}
	if read := readStory(t, workspace, "1", "2"); !reflect.DeepEqual(read, fromInProgress) {
		t.Errorf("ReadStory() = %+v, want %+v", read, fromInProgress)
	}
}

func TestADiscardedStoryKeepsItsReasonInItsDocumentAndADiscardWithoutAReasonChangesNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	created := createStory(t, workspace, core.NewStory{Iteration: "1", Label: "1", Title: "Obsolete", Document: criteria()})

	_, refused := workspace.ChangeStoryStatus(core.StatusChange{Iteration: "1", Label: "1", Status: "discarded"})
	unchanged := readStory(t, workspace, "1", "1")
	story := changeStatus(t, workspace, core.StatusChange{
		Iteration: "1", Label: "1", Status: "discarded", Reason: "Replaced by story 2",
	})

	if refused == nil || !strings.Contains(refused.Error(), `"reason"`) || !reflect.DeepEqual(unchanged, created) {
		t.Errorf("discard without a reason error = %v and story %+v, want a refusal naming \"reason\" and %+v", refused, unchanged, created)
	}
	want := map[string]any{"acceptance_criteria": []any{"It works."}, "discard_reason": "Replaced by story 2"}
	if story.Status != "discarded" || story.ClosedAt == "" || story.UpdatedAt != story.ClosedAt || !reflect.DeepEqual(story.Document, want) {
		t.Errorf("ChangeStoryStatus() = %+v, want it discarded with a closing date and the document %v", story, want)
	}
	if read := readStory(t, workspace, "1", "1"); !reflect.DeepEqual(read, story) {
		t.Errorf("ReadStory() = %+v, want %+v", read, story)
	}
}
