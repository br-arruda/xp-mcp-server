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
	created := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Started", Document: criteria()})

	story, err := workspace.ChangeItemStatus(core.StatusChange{Label: "3", Version: created.Version, Status: "in_progress"})
	if err != nil {
		t.Fatalf("ChangeItemStatus() error = %v", err)
	}

	if story.StartedAt == "" || story.UpdatedAt != story.StartedAt || story.ClosedAt != "" {
		t.Errorf("ChangeItemStatus() = %+v, want a start date equal to the date of last update and no closing date", story)
	}
	want := created
	want.Status, want.UpdatedAt, want.StartedAt, want.Version = "in_progress", story.UpdatedAt, story.StartedAt, story.Version
	if !reflect.DeepEqual(story, want) {
		t.Errorf("ChangeItemStatus() = %+v, want %+v", story, want)
	}
	if read := readItem(t, workspace, "3"); !reflect.DeepEqual(read, story) {
		t.Errorf("ReadItem() = %+v, want %+v", read, story)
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
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Returned", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Finished", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "in_progress", By: "agent 7"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "in_progress", By: "agent 8"})

	returned := changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "pending"})
	done := changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done", By: "agent 9"})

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
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Taken", Document: criteria()})

	story := changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "in_progress", By: "agent 7"})

	if story.StartedBy != "agent 7" || story.StartedAt == "" || !reflect.DeepEqual(story.Document, criteria()) {
		t.Errorf("ChangeItemStatus() = %+v, want it started by \"agent 7\" with the document as created", story)
	}
	if read := readItem(t, workspace, "3"); !reflect.DeepEqual(read, story) {
		t.Errorf("ReadItem() = %+v, want %+v", read, story)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(storedRecords(t, databaseOf(home, "feature-a"), "story")[0].Document), &stored); err != nil ||
		stored["started_by"] != "agent 7" {
		t.Errorf("stored document = %v (%v), want who started it in it", stored, err)
	}
}

func readItem(t *testing.T, workspace core.Workspace, label string) core.Item {
	t.Helper()
	story, err := workspace.ReadItem(core.ItemLabels{Label: label})
	if err != nil {
		t.Fatalf("ReadItem() error = %v", err)
	}
	return story
}

func TestReturningAStartedStoryToPendingRemovesItsStartDate(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Returned", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "in_progress"})

	story := changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "pending"})

	if story.Status != "pending" || story.StartedAt != "" || story.ClosedAt != "" || story.UpdatedAt < started.UpdatedAt {
		t.Errorf("ChangeItemStatus() = %+v, want it pending, without a start date, updated after %s", story, started.UpdatedAt)
	}
	database := databaseOf(home, "feature-a")
	var stored map[string]any
	if err := json.Unmarshal([]byte(storedRecords(t, database, "story")[0].Document), &stored); err != nil || !reflect.DeepEqual(stored, criteria()) {
		t.Errorf("stored document = %v (%v), want %v", stored, err, criteria())
	}
}

func changeStatus(t *testing.T, workspace core.Workspace, change core.StatusChange) core.Item {
	t.Helper()
	if change.Version == "" {
		change.Version = readItem(t, workspace, change.Label).Version
	}
	story, err := workspace.ChangeItemStatus(change)
	if err != nil {
		t.Fatalf("ChangeItemStatus() error = %v", err)
	}
	return story
}

func TestAStoryDoneFromPendingOrInProgressRecordsItsClosingDate(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Never started", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Started", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "in_progress"})

	fromPending := changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	fromInProgress := changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done"})

	for _, story := range []core.Item{fromPending, fromInProgress} {
		if story.Status != "done" || story.ClosedAt == "" || story.UpdatedAt != story.ClosedAt {
			t.Errorf("ChangeItemStatus() = %+v, want it done with a closing date equal to the date of last update", story)
		}
	}
	if fromPending.StartedAt != "" || fromInProgress.StartedAt != started.StartedAt {
		t.Errorf("start dates = %q and %q, want none and %q", fromPending.StartedAt, fromInProgress.StartedAt, started.StartedAt)
	}
	if read := readItem(t, workspace, "2"); !reflect.DeepEqual(read, fromInProgress) {
		t.Errorf("ReadItem() = %+v, want %+v", read, fromInProgress)
	}
}

func TestADiscardedStoryKeepsItsReasonInItsDocumentAndADiscardWithoutAReasonChangesNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	created := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Obsolete", Document: criteria()})

	_, refused := workspace.ChangeItemStatus(core.StatusChange{Label: "1", Status: "discarded"})
	unchanged := readItem(t, workspace, "1")
	story := changeStatus(t, workspace, core.StatusChange{
		Label: "1", Status: "discarded", Reason: "Replaced by story 2",
	})

	if refused == nil || !strings.Contains(refused.Error(), `"reason"`) || !reflect.DeepEqual(unchanged, created) {
		t.Errorf("discard without a reason error = %v and story %+v, want a refusal naming \"reason\" and %+v", refused, unchanged, created)
	}
	want := map[string]any{"acceptance_criteria": []any{"It works."}, "discard_reason": "Replaced by story 2"}
	if story.Status != "discarded" || story.ClosedAt == "" || story.UpdatedAt != story.ClosedAt || !reflect.DeepEqual(story.Document, want) {
		t.Errorf("ChangeItemStatus() = %+v, want it discarded with a closing date and the document %v", story, want)
	}
	if read := readItem(t, workspace, "1"); !reflect.DeepEqual(read, story) {
		t.Errorf("ReadItem() = %+v, want %+v", read, story)
	}
}

func TestAStatusChangeFromAStaleVersionIsRefusedCarryingTheCurrentItemAndChangesNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	pending := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Pending", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Started", Document: criteria()})
	started := changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "in_progress"})
	for _, read := range []core.Item{pending, started} {
		if _, err := workspace.ChangeItem(core.ItemChange{Label: read.Label, Version: read.Version, Title: "Edited since"}); err != nil {
			t.Fatal(err)
		}
	}

	for _, stale := range []struct {
		read core.Item
		to   core.StatusChange
	}{
		{pending, core.StatusChange{Label: "1", Status: "in_progress"}},
		{started, core.StatusChange{Label: "2", Status: "pending"}},
		{started, core.StatusChange{Label: "2", Status: "done"}},
		{started, core.StatusChange{Label: "2", Status: "discarded", Reason: "Obsolete"}},
	} {
		stale.to.Version = stale.read.Version

		_, err := workspace.ChangeItemStatus(stale.to)

		current := readItem(t, workspace, stale.read.Label)
		content, _ := json.Marshal(current)
		want := `story "` + current.Label + `" changed since version ` + stale.read.Version + " was read, and nothing was changed"
		if err == nil || !strings.Contains(err.Error(), want) || !strings.HasSuffix(err.Error(), "\n"+string(content)) {
			t.Errorf("ChangeItemStatus(%+v) error = %v, want one containing %q and ending with the current story %s", stale.to, err, want, content)
		}
		if current.Title != "Edited since" || current.Status != stale.read.Status {
			t.Errorf("story after a refused change to %s = %+v, want it as edited, still %s", stale.to.Status, current, stale.read.Status)
		}
	}
}
