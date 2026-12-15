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
		Position: 2, CreatedAt: last.CreatedAt, UpdatedAt: last.CreatedAt, Document: document, Version: story.Version,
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

func TestACreationWhoseDocumentCarriesALabelOrATypeIsRefusedSoThatTheItemCanBeEdited(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	withLabel := criteria()
	withLabel["label"] = "2"
	withType := timeBoxed()
	withType["type"] = "story"

	_, story := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: withLabel})
	_, spike := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: withType})

	for _, refusal := range []struct {
		err  error
		want string
	}{
		{story, `the story field "label" is not part of its document; the label of a story is given apart and never changes`},
		{spike, `the spike field "type" is not part of its document; a spike is created as a spike and never changes type`},
	} {
		if refusal.err == nil || refusal.err.Error() != refusal.want {
			t.Errorf("creation error = %v, want %q", refusal.err, refusal.want)
		}
	}
	database := databaseOf(home, "feature-a")
	if stored := append(storedRecords(t, database, "story"), storedRecords(t, database, "spike")...); len(stored) != 0 {
		t.Errorf("stored items = %+v, want none", stored)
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

func TestAStoryIsReadWholeByItsLabelAloneWhateverItsStatusSayingItsIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Another", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "4", Title: "Wanted", Document: map[string]any{
		"acceptance_criteria": []any{"It is read."}, "points": float64(5), "risk": map[string]any{"level": "high"},
	}})
	discarded := changeStatus(t, workspace, core.StatusChange{Label: "4", Status: "discarded", Reason: "Obsolete"})

	story, err := workspace.ReadItem(core.ItemLabels{Label: "4"})
	if err != nil {
		t.Fatalf("ReadItem() error = %v", err)
	}

	want := discarded
	if want.Title != "Wanted" || want.Iteration != "2" || want.Document["points"] != float64(5) || !reflect.DeepEqual(story, want) {
		t.Errorf("ReadItem() = %+v, want %+v", story, want)
	}
}

func TestReadingAnItemThatDoesNotExistIsRefusedNamingItAndItsProject(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Only", Document: criteria()})

	_, missing := workspace.ReadItem(core.ItemLabels{Project: "feature-a", Label: "7"})

	if missing == nil || !strings.Contains(missing.Error(), `story or spike "7" does not exist in project "feature-a"`) {
		t.Errorf("ReadItem() of a missing item error = %v, want one naming item \"7\" and project \"feature-a\"", missing)
	}
}

func TestAnItemNamedWithATypeThatIsNotItsOwnIsRefusedSayingWhatItIsAndNothingChanges(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "S1", Type: "spike"}); err != nil {
		t.Fatalf("DeleteItem() of a spike named as a spike error = %v", err)
	}

	for _, refused := range []struct {
		call string
		err  error
		want string
	}{
		{"ReadItem", errorOf(workspace.ReadItem(core.ItemLabels{Label: "1", Type: "spike"})), `"1" is a story, not a spike`},
		{"DeleteItem", errorOf(workspace.DeleteItem(core.ItemLabels{Label: "1", Type: "spike"})), `"1" is a story, not a spike`},
		{"ReadDeletedItem", errorOf(workspace.ReadDeletedItem(core.ItemLabels{Label: "S1", Type: "story"})), `"S1" is a spike, not a story`},
		{"RecoverItem", errorOf(workspace.RecoverItem(core.ItemRecovery{Label: "S1", Type: "story", Status: "pending"})), `"S1" is a spike, not a story`},
	} {
		if refused.err == nil || refused.err.Error() != refused.want {
			t.Errorf("%s() error = %v, want %q", refused.call, refused.err, refused.want)
		}
	}
	if story := readItem(t, workspace, "1"); story.Status != "pending" {
		t.Errorf("story after the refusals = %+v, want it pending", story)
	}
}

func errorOf[T any](_ T, err error) error {
	return err
}
