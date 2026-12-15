package core_test

import (
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAnEditThatBreaksARuleOfTheCreationIsRefusedSayingWhyAndChangesNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "in_progress"})

	for _, refused := range []struct {
		label    string
		document map[string]any
		want     string
	}{
		{"1", map[string]any{"acceptance_criteria": []any{}}, `the story field "acceptance_criteria" is empty`},
		{"1", map[string]any{"points": "2h"}, `the story field "points" must be a number`},
		{"1", map[string]any{"theme": 3}, `the story field "theme" must be a text`},
		{"1", map[string]any{"origin": []any{"Review"}}, `the story field "origin" must be a text`},
		{"1", map[string]any{"started_at": "2026-01-01"}, `the story field "started_at" is written by the server`},
		{"1", map[string]any{"discard_reason": "Obsolete"}, `the story field "discard_reason" is written by the server`},
		{"S1", map[string]any{"uncertainties": []any{}}, `the spike field "uncertainties" is empty`},
		{"S1", map[string]any{"time_box": ""}, `the spike field "time_box" must be a text that is not empty`},
		{"S1", map[string]any{"started_by": "agent 8"}, `the spike field "started_by" is written by the server`},
		{"S1", map[string]any{"discovery": "It works."}, `the spike field "discovery" is written by the server`},
		{"1", map[string]any{"deleted_at": "2026-01-01"}, `the story field "deleted_at" is written by the server`},
		{"S1", map[string]any{"status_before_deletion": "pending"}, `the spike field "status_before_deletion" is written by the server`},
	} {
		before := readItem(t, workspace, refused.label)

		_, err := workspace.ChangeItem(core.ItemChange{Label: refused.label, Version: before.Version, Document: refused.document})

		if err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Errorf("ChangeItem(%s, %v) error = %v, want one containing %q", refused.label, refused.document, err, refused.want)
		}
		if after := readItem(t, workspace, refused.label); after.Version != before.Version {
			t.Errorf("ChangeItem(%s, %v) changed the item to %+v", refused.label, refused.document, after)
		}
	}
}

func TestADoneOrDiscardedItemIsNeverEditedSayingSinceWhenItIsClosed(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})
	done := changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	discarded := changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "discarded", Reason: "Obsolete"})

	for _, closed := range []core.Item{done, discarded} {
		_, err := workspace.ChangeItem(core.ItemChange{Label: closed.Label, Version: closed.Version, Title: "Reopened"})

		want := closed.Type + ` "` + closed.Label + `" is ` + closed.Status + " since " + closed.ClosedAt +
			"; a done or discarded " + closed.Type + " never changes again"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ChangeItem(%s) error = %v, want one containing %q", closed.Label, err, want)
		}
		if after := readItem(t, workspace, closed.Label); after.Version != closed.Version {
			t.Errorf("ChangeItem(%s) changed the item to %+v", closed.Label, after)
		}
	}
}

func TestAnEditOfTheLabelOrTheTypeIsRefusedSayingThatTheyNeverChange(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	story := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})

	for _, refused := range []struct {
		document map[string]any
		want     string
	}{
		{map[string]any{"label": "2"}, `the label of story "1" never changes; create another story with the new label and discard this one`},
		{map[string]any{"type": "spike"}, `the type of story "1" never changes; create a spike and discard this story`},
	} {
		_, err := workspace.ChangeItem(core.ItemChange{Label: "1", Version: story.Version, Document: refused.document})

		if err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Errorf("ChangeItem(%v) error = %v, want one containing %q", refused.document, err, refused.want)
		}
	}
	if after := readItem(t, workspace, "1"); after.Version != story.Version {
		t.Errorf("ChangeItem() changed the story to %+v", after)
	}
}

func TestAStoryWithPointsFromBeforeTheScaleIsReadListedAndStartedButEditedOnlyWithPointsOfTheScale(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: databaseOf(home, "feature-a")}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)
	if _, err := db.Exec(`UPDATE records SET document = json_set(document, '$.points', 0.5) WHERE type = 'story' AND label = '1'`); err != nil {
		t.Fatal(err)
	}

	if read := readItem(t, workspace, "1"); read.Document["points"] != 0.5 {
		t.Errorf("ReadItem(1) = %+v, want its points 0.5", read)
	}
	if listed := readBacklog(t, workspace, "").Iterations[0].Items[0]; listed.Points != 0.5 {
		t.Errorf("backlog item = %+v, want its points 0.5", listed)
	}
	started := changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "in_progress"})
	_, err = workspace.ChangeItem(core.ItemChange{Label: "1", Version: started.Version, Title: "Renamed"})
	if err == nil || !strings.Contains(err.Error(), `the story field "points" is 0.5`) || !strings.Contains(err.Error(), "1, 2, 3, 5, 8, 13 or 21") {
		t.Errorf("ChangeItem(1) of the title only error = %v, want one saying the points are 0.5 and listing the scale", err)
	}
	edited, err := workspace.ChangeItem(core.ItemChange{
		Label: "1", Version: started.Version, Title: "Renamed", Document: map[string]any{"points": float64(3)},
	})
	if err != nil || edited.Title != "Renamed" || edited.Document["points"] != float64(3) {
		t.Errorf("ChangeItem(1) with 3 points = %+v, %v; want it renamed with 3 points", edited, err)
	}
}
