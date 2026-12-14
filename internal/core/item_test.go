package core_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAStoryIsCreatedPendingAfterTheStoriesAlreadyInItsIteration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	iteration := createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Earlier", Document: criteria()})
	document := map[string]any{
		"acceptance_criteria": []any{"The story is created."},
		"points":              float64(2),
		"risk":                map[string]any{"level": "high"},
	}

	story, err := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "B1", Title: "Later", Document: document})
	if err != nil {
		t.Fatalf("CreateStory() error = %v", err)
	}

	database := databaseOf(home, "feature-a")
	stored := storedRecords(t, database, "story")
	if len(stored) != 2 {
		t.Fatalf("stored stories = %+v, want two", stored)
	}
	last := stored[1]
	want := core.Item{
		ID: last.ID, Type: "story", Iteration: "1", Label: "B1", Title: "Later", Status: "pending",
		Position: 2, CreatedAt: last.CreatedAt, UpdatedAt: last.CreatedAt, Document: document,
	}
	if !reflect.DeepEqual(story, want) {
		t.Errorf("CreateStory() = %+v, want %+v", story, want)
	}
	if last.Parent != iteration.ID || last.Position != 2 || last.Status != "pending" || stored[0].Position != 1 {
		t.Errorf("stored stories = %+v, want the new one pending at position 2 under iteration %d", stored, iteration.ID)
	}
	var storedDocument map[string]any
	if err := json.Unmarshal([]byte(last.Document), &storedDocument); err != nil || !reflect.DeepEqual(storedDocument, document) {
		t.Errorf("stored document = %s (%v), want %v", last.Document, err, document)
	}
}

func TestAStoryForAnIterationThatDoesNotExistIsRefusedNamingTheIteration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})

	_, err := workspace.CreateStory(core.NewItem{Iteration: "7", Label: "1", Title: "Lost", Document: criteria()})

	if err == nil || !strings.Contains(err.Error(), `iteration "7" does not exist`) {
		t.Errorf("CreateStory() error = %v, want one saying iteration \"7\" does not exist", err)
	}
	database := databaseOf(home, "feature-a")
	if stored := storedRecords(t, database, "story"); len(stored) != 0 {
		t.Errorf("stored stories = %+v, want none", stored)
	}
}

func TestAStoryLabelIsRefusedAgainInAnyIterationOfTheProjectSayingWhichIterationHoldsIt(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Original", Document: criteria()})

	_, repeated := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "3", Title: "Copy", Document: criteria()})
	_, elsewhere := workspace.CreateStory(core.NewItem{Iteration: "2", Label: "3", Title: "Other", Document: criteria()})
	_, sameAsAnIteration := workspace.CreateStory(core.NewItem{Iteration: "2", Label: "1", Title: "Named like an iteration", Document: criteria()})

	if repeated == nil || !strings.Contains(repeated.Error(), `story "3" already exists in iteration "1"`) {
		t.Errorf("CreateStory() in the same iteration error = %v, want one saying story \"3\" already exists", repeated)
	}
	if elsewhere == nil || !strings.Contains(elsewhere.Error(), `story "3" already exists in iteration "1"`) {
		t.Errorf("CreateStory() in another iteration error = %v, want one saying story \"3\" already exists in iteration \"1\"", elsewhere)
	}
	if sameAsAnIteration != nil {
		t.Errorf("CreateStory() with the label of an iteration error = %v, want nil", sameAsAnIteration)
	}
	database := databaseOf(home, "feature-a")
	if stored := storedRecords(t, database, "story"); len(stored) != 2 || stored[0].Title != "Original" || stored[1].Title != "Named like an iteration" {
		t.Errorf("stored stories = %+v, want the original and the one named like an iteration", stored)
	}
}

func criteria() map[string]any {
	return map[string]any{"acceptance_criteria": []any{"It works."}}
}

func createStory(t *testing.T, workspace core.Workspace, request core.NewItem) core.Item {
	t.Helper()
	story, err := workspace.CreateStory(request)
	if err != nil {
		t.Fatal(err)
	}
	return story
}

func TestAStoryIsReadWholeByTheLabelsOfItsIterationAndItsOwnWhateverItsStatus(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Another", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "4", Title: "Wanted", Document: map[string]any{
		"acceptance_criteria": []any{"It is read."}, "points": float64(5), "risk": map[string]any{"level": "high"},
	}})
	discarded := changeStatus(t, workspace, core.StatusChange{Iteration: "2", Label: "4", Status: "discarded", Reason: "Obsolete"})

	story, err := workspace.ReadItem(core.ItemLabels{Iteration: "2", Label: "4"})
	if err != nil {
		t.Fatalf("ReadItem() error = %v", err)
	}

	want := discarded
	if want.Title != "Wanted" || want.Document["points"] != float64(5) || !reflect.DeepEqual(story, want) {
		t.Errorf("ReadItem() = %+v, want %+v", story, want)
	}
}

func TestReadingAStoryOrAnIterationThatDoesNotExistIsRefusedNamingIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Only", Document: criteria()})

	_, missingIteration := workspace.ReadItem(core.ItemLabels{Iteration: "9", Label: "1"})
	_, missingStory := workspace.ReadItem(core.ItemLabels{Project: "feature-a", Iteration: "1", Label: "7"})

	if missingIteration == nil || !strings.Contains(missingIteration.Error(), `iteration "9" does not exist`) {
		t.Errorf("ReadItem() in a missing iteration error = %v, want one naming iteration \"9\"", missingIteration)
	}
	if missingStory == nil || !strings.Contains(missingStory.Error(), `story or spike "7" does not exist in iteration "1"`) {
		t.Errorf("ReadItem() of a missing story error = %v, want one naming story \"7\"", missingStory)
	}
}
