package core_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestASpikeIsCreatedPendingInTheOneOrderOfTheStoriesAndSpikesOfItsIteration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	iteration := createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story first", Document: criteria()})
	document := map[string]any{
		"uncertainties": []any{"Does the driver offer the JSON functions?"},
		"time_box":      "2h",
		"risk":          map[string]any{"level": "high"},
	}

	spike, err := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "S1", Title: "Spike second", Document: document})
	if err != nil {
		t.Fatalf("CreateSpike() error = %v", err)
	}
	story := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Story third", Document: criteria()})

	stored := storedRecords(t, databaseOf(home, "feature-a"), "spike")
	if len(stored) != 1 {
		t.Fatalf("stored spikes = %+v, want one", stored)
	}
	want := core.Item{
		ID: stored[0].ID, Type: "spike", Iteration: "1", Label: "S1", Title: "Spike second", Status: "pending",
		Position: 2, CreatedAt: stored[0].CreatedAt, UpdatedAt: stored[0].CreatedAt, Document: document,
	}
	if spike.CreatedAt == "" || !reflect.DeepEqual(spike, want) {
		t.Errorf("CreateSpike() = %+v, want %+v", spike, want)
	}
	if stored[0].Parent != iteration.ID || stored[0].Status != "pending" || stored[0].Position != 2 {
		t.Errorf("stored spike = %+v, want it pending at position 2 under iteration %d", stored[0], iteration.ID)
	}
	var storedDocument map[string]any
	if err := json.Unmarshal([]byte(stored[0].Document), &storedDocument); err != nil || !reflect.DeepEqual(storedDocument, document) {
		t.Errorf("stored document = %s (%v), want %v", stored[0].Document, err, document)
	}
	if story.Position != 3 {
		t.Errorf("story created after the spike has position %d, want 3", story.Position)
	}
}

func TestALabelIsUniqueInItsProjectAcrossStoriesAndSpikesOfEveryIteration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Story", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "4", Title: "Spike", Document: timeBoxed()})

	_, spikeOverStory := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "3", Title: "Copy", Document: timeBoxed()})
	_, storyOverSpike := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "4", Title: "Copy", Document: criteria()})
	_, spikeOverSpike := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "4", Title: "Copy", Document: timeBoxed()})
	_, spikeOverStoryElsewhere := workspace.CreateSpike(core.NewItem{Iteration: "2", Label: "3", Title: "Other", Document: timeBoxed()})
	_, storyOverSpikeElsewhere := workspace.CreateStory(core.NewItem{Iteration: "2", Label: "4", Title: "Other", Document: criteria()})

	for name, refusal := range map[string]struct {
		err  error
		want string
	}{
		"a spike with the label of a story":                      {spikeOverStory, `story "3" already exists in iteration "1"`},
		"a story with the label of a spike":                      {storyOverSpike, `spike "4" already exists in iteration "1"`},
		"a spike with the label of a spike":                      {spikeOverSpike, `spike "4" already exists in iteration "1"`},
		"a spike in another iteration with the label of a story": {spikeOverStoryElsewhere, `story "3" already exists in iteration "1"`},
		"a story in another iteration with the label of a spike": {storyOverSpikeElsewhere, `spike "4" already exists in iteration "1"`},
	} {
		if refusal.err == nil || !strings.Contains(refusal.err.Error(), refusal.want) {
			t.Errorf("%s: error = %v, want one containing %q", name, refusal.err, refusal.want)
		}
	}
	database := databaseOf(home, "feature-a")
	if stories, spikes := storedRecords(t, database, "story"), storedRecords(t, database, "spike"); len(stories) != 1 || len(spikes) != 1 {
		t.Errorf("stored stories = %+v and spikes = %+v, want only the story and the spike created first", stories, spikes)
	}
}

func TestASpikeWithAnInvalidDocumentOrForAnIterationThatDoesNotExistIsRefusedAndNothingIsStored(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})

	_, withoutTimeBox := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "1", Title: "Open-ended",
		Document: map[string]any{"uncertainties": []any{"Does it work?"}}})
	_, withoutTitle := workspace.CreateSpike(core.NewItem{Iteration: "1", Label: "1", Document: timeBoxed()})
	_, lost := workspace.CreateSpike(core.NewItem{Iteration: "7", Label: "1", Title: "Lost", Document: timeBoxed()})

	if withoutTimeBox == nil || !strings.Contains(withoutTimeBox.Error(), `"time_box"`) {
		t.Errorf("CreateSpike() without a time box error = %v, want one naming \"time_box\"", withoutTimeBox)
	}
	if withoutTitle == nil || !strings.Contains(withoutTitle.Error(), `the spike field "title" is empty`) {
		t.Errorf("CreateSpike() without a title error = %v, want one naming the empty title", withoutTitle)
	}
	if lost == nil || !strings.Contains(lost.Error(), `iteration "7" does not exist`) {
		t.Errorf("CreateSpike() in a missing iteration error = %v, want one naming iteration \"7\"", lost)
	}
	if stored := storedRecords(t, databaseOf(home, "feature-a"), "spike"); len(stored) != 0 {
		t.Errorf("stored spikes = %+v, want none", stored)
	}
}

func timeBoxed() map[string]any {
	return map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "2h"}
}

func createSpike(t *testing.T, workspace core.Workspace, request core.NewItem) core.Item {
	t.Helper()
	spike, err := workspace.CreateSpike(request)
	if err != nil {
		t.Fatal(err)
	}
	return spike
}

func TestASpikeGoesThroughTheStatusesOfAStoryWithTheSameRulesAndIsReadWhole(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	created := createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})

	started := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "S1", Status: "in_progress", By: "agent 7"})
	_, again := workspace.ChangeItemStatus(core.StatusChange{Iteration: "1", Label: "S1", Status: "in_progress"})
	returned := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "S1", Status: "pending"})
	_, withoutReason := workspace.ChangeItemStatus(core.StatusChange{Iteration: "1", Label: "S1", Status: "discarded"})
	discarded := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "S1", Status: "discarded", Reason: "Answered elsewhere"})
	_, reopened := workspace.ChangeItemStatus(core.StatusChange{Iteration: "1", Label: "S1", Status: "pending"})

	if started.Type != "spike" || started.StartedBy != "agent 7" || started.StartedAt == "" || started.UpdatedAt != started.StartedAt {
		t.Errorf("started spike = %+v, want a spike started now by \"agent 7\"", started)
	}
	if want := `spike "S1" is already in_progress since ` + started.StartedAt + ` by "agent 7"`; again == nil || !strings.Contains(again.Error(), want) {
		t.Errorf("starting the spike again error = %v, want one containing %q", again, want)
	}
	if returned.Status != "pending" || returned.StartedAt != "" || returned.StartedBy != "" || !reflect.DeepEqual(returned.Document, created.Document) {
		t.Errorf("spike back to pending = %+v, want it pending without who started it nor when", returned)
	}
	if withoutReason == nil || !strings.Contains(withoutReason.Error(), `discarding a spike needs the argument "reason"`) {
		t.Errorf("discarding the spike without a reason error = %v, want one naming \"reason\"", withoutReason)
	}
	wantDocument := map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "2h", "discard_reason": "Answered elsewhere"}
	if discarded.ClosedAt == "" || discarded.UpdatedAt != discarded.ClosedAt || !reflect.DeepEqual(discarded.Document, wantDocument) {
		t.Errorf("discarded spike = %+v, want it closed with the document %v", discarded, wantDocument)
	}
	if want := `spike "S1" is discarded since ` + discarded.ClosedAt; reopened == nil ||
		!strings.Contains(reopened.Error(), want) || !strings.Contains(reopened.Error(), "never changes again") {
		t.Errorf("reopening the discarded spike error = %v, want one containing %q", reopened, want)
	}
	if read := readItem(t, workspace, "1", "S1"); !reflect.DeepEqual(read, discarded) {
		t.Errorf("ReadItem() = %+v, want %+v", read, discarded)
	}
}

func TestConcludingASpikeKeepsItsDiscoveryInItsDocumentAndWithoutItChangesNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})
	started := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "S1", Status: "in_progress"})

	_, refused := workspace.ChangeItemStatus(core.StatusChange{Iteration: "1", Label: "S1", Status: "done"})
	unchanged := readItem(t, workspace, "1", "S1")
	done := changeStatus(t, workspace, core.StatusChange{Iteration: "1", Label: "S1", Status: "done", Discovery: "It works with WAL."})

	if refused == nil || !strings.Contains(refused.Error(), `"discovery"`) || !reflect.DeepEqual(unchanged, started) {
		t.Errorf("concluding without a discovery error = %v and spike %+v, want a refusal naming \"discovery\" and %+v", refused, unchanged, started)
	}
	want := map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "2h", "discovery": "It works with WAL."}
	if done.Status != "done" || done.ClosedAt == "" || done.StartedAt != started.StartedAt || !reflect.DeepEqual(done.Document, want) {
		t.Errorf("concluded spike = %+v, want it done, still started at %s, with the document %v", done, started.StartedAt, want)
	}
	if read := readItem(t, workspace, "1", "S1"); !reflect.DeepEqual(read, done) {
		t.Errorf("ReadItem() = %+v, want %+v", read, done)
	}
}
