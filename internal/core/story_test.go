package core_test

import (
	"encoding/json"
	"path/filepath"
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
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "14a", Title: "Earlier", Document: criteria()})
	document := map[string]any{
		"acceptance_criteria": []any{"The story is created."},
		"points":              "Spike 2h",
		"risk":                map[string]any{"level": "high"},
	}

	story, err := workspace.CreateStory(core.NewStory{Iteration: "1", Label: "B1", Title: "Later", Document: document})
	if err != nil {
		t.Fatalf("CreateStory() error = %v", err)
	}

	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	stored := storedRecords(t, database, "story")
	if len(stored) != 2 {
		t.Fatalf("stored stories = %+v, want two", stored)
	}
	last := stored[1]
	want := core.Story{
		ID: last.ID, Iteration: "1", Label: "B1", Title: "Later", Status: "pending",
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

	_, err := workspace.CreateStory(core.NewStory{Iteration: "7", Label: "1", Title: "Lost", Document: criteria()})

	if err == nil || !strings.Contains(err.Error(), `iteration "7" does not exist`) {
		t.Errorf("CreateStory() error = %v, want one saying iteration \"7\" does not exist", err)
	}
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "story"); len(stored) != 0 {
		t.Errorf("stored stories = %+v, want none", stored)
	}
}

func TestAStoryLabelIsRefusedTwiceInAnIterationButAcceptedInAnother(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "3", Title: "Original", Document: criteria()})

	_, repeated := workspace.CreateStory(core.NewStory{Iteration: "1", Label: "3", Title: "Copy", Document: criteria()})
	_, elsewhere := workspace.CreateStory(core.NewStory{Iteration: "2", Label: "3", Title: "Other", Document: criteria()})

	if repeated == nil || !strings.Contains(repeated.Error(), `story "3" already exists in iteration "1"`) {
		t.Errorf("CreateStory() in the same iteration error = %v, want one saying story \"3\" already exists", repeated)
	}
	if elsewhere != nil {
		t.Errorf("CreateStory() in another iteration error = %v, want nil", elsewhere)
	}
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "story"); len(stored) != 2 || stored[0].Title != "Original" || stored[1].Title != "Other" {
		t.Errorf("stored stories = %+v, want the original and the one in the other iteration", stored)
	}
}

func criteria() map[string]any {
	return map[string]any{"acceptance_criteria": []any{"It works."}}
}

func createStory(t *testing.T, workspace core.Workspace, request core.NewStory) core.Story {
	t.Helper()
	story, err := workspace.CreateStory(request)
	if err != nil {
		t.Fatal(err)
	}
	return story
}

func TestAStoryIsReadWholeByTheLabelsOfItsIterationAndItsOwnWhateverItsStatus(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "3", Title: "Same label elsewhere", Document: criteria()})
	created := createStory(t, workspace, core.NewStory{Iteration: "2", Label: "3", Title: "Wanted", Document: map[string]any{
		"acceptance_criteria": []any{"It is read."}, "points": "Spike 2h", "risk": map[string]any{"level": "high"},
	}})
	setStatus(t, filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db"), created.ID, "discarded")

	story, err := workspace.ReadStory(core.StoryName{Iteration: "2", Label: "3"})
	if err != nil {
		t.Fatalf("ReadStory() error = %v", err)
	}

	want := created
	want.Status = "discarded"
	if !reflect.DeepEqual(story, want) {
		t.Errorf("ReadStory() = %+v, want %+v", story, want)
	}
}

func TestReadingAStoryOrAnIterationThatDoesNotExistIsRefusedNamingIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "1", Title: "Only", Document: criteria()})

	_, missingIteration := workspace.ReadStory(core.StoryName{Iteration: "9", Label: "1"})
	_, missingStory := workspace.ReadStory(core.StoryName{Project: "feature-a", Iteration: "1", Label: "7"})

	if missingIteration == nil || !strings.Contains(missingIteration.Error(), `iteration "9" does not exist`) {
		t.Errorf("ReadStory() in a missing iteration error = %v, want one naming iteration \"9\"", missingIteration)
	}
	if missingStory == nil || !strings.Contains(missingStory.Error(), `story "7" does not exist in iteration "1"`) {
		t.Errorf("ReadStory() of a missing story error = %v, want one naming story \"7\"", missingStory)
	}
}
