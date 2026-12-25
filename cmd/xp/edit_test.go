package main

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// The path of the file comes after it.
const changedElsewhere = `story 1 changed since it was read, and nothing was changed; this is the story now:` + "\n" +
	"# Story 1: Changed elsewhere\n\n- **Iteration:** 1\n- **Status:** pending\n- **File:** "

func TestAChangeFromAStaleReadIsRefusedShowingTheItemAsItIsNow(t *testing.T) {
	workspace, read := storyChangedElsewhere(t)

	_, err := changeItem(workspace, read, core.ItemChange{Number: "1", Fields: map[string]any{"title": "Mine"}})

	if err == nil || !strings.HasPrefix(err.Error(), changedElsewhere) || !strings.HasSuffix(err.Error(), "\n## Acceptance criteria\n\n- [x] It works.") {
		t.Errorf("changeItem() from a stale read = %v, want %q", err, changedElsewhere)
	}
	if story, _ := workspace.ReadItem(core.ItemName{Number: "1"}); story.Title != "Changed elsewhere" {
		t.Errorf("story after the refused change = %+v, want the title written elsewhere", story)
	}
}

func TestAMoveOrAStatusChangeFromAStaleReadIsRefusedShowingTheItemAsItIsNow(t *testing.T) {
	workspace, read := storyChangedElsewhere(t)

	_, moved := changeIteration(workspace, read, core.ItemMove{Number: "1", Iteration: "2"})
	_, started := changeItemStatus(workspace, read, core.StatusChange{Number: "1", Status: "in_progress"})

	for name, err := range map[string]error{"changeIteration()": moved, "changeItemStatus()": started} {
		if err == nil || !strings.HasPrefix(err.Error(), changedElsewhere) || !strings.HasSuffix(err.Error(), "\n## Acceptance criteria\n\n- [x] It works.") {
			t.Errorf("%s from a stale read = %v, want %q", name, err, changedElsewhere)
		}
	}
	if story, _ := workspace.ReadItem(core.ItemName{Number: "1"}); story.Status != "pending" {
		t.Errorf("story after the refused changes = %+v, want it still pending", story)
	}
}

func TestAStartFromAReadOlderThanAnotherStartIsToldWhoHasTheItem(t *testing.T) {
	workspace, _ := storyChangedElsewhere(t)
	read, err := workspace.ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := changeItemStatus(workspace, read, core.StatusChange{Number: "1", Status: "in_progress"}); err != nil {
		t.Fatal(err)
	}

	_, err = changeItemStatus(workspace, read, core.StatusChange{Number: "1", Status: "in_progress"})

	if err == nil || !strings.HasPrefix(err.Error(), "story 1 is already in progress on laptop, since ") {
		t.Errorf("a second start error = %v, want who has the story", err)
	}
}

func storyChangedElsewhere(t *testing.T) (core.Workspace, core.Item) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	workspace, err := core.OpenWorkspace(gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject(core.NewProject{Label: "feature-a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Title: "First"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Title: "Second"}); err != nil {
		t.Fatal(err)
	}
	read, err := workspace.CreateStory(core.NewItem{
		Iteration: "1", Title: "Story one", AcceptanceCriteria: "- [x] It works.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ChangeItem(core.ItemChange{Number: "1", Version: read.Version, Fields: map[string]any{"title": "Changed elsewhere"}}); err != nil {
		t.Fatal(err)
	}
	return workspace, read
}

func TestASettingsChangeFromAStaleReadIsRefusedShowingTheSettingsAsTheyAreNow(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace, err := core.OpenWorkspace(gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject(core.NewProject{Label: "feature-a"}); err != nil {
		t.Fatal(err)
	}
	read, err := workspace.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	current, err := workspace.ChangeSettings(core.SettingsChange{LanguageMode: "user", Version: read.Version})
	if err != nil {
		t.Fatal(err)
	}
	var shown strings.Builder
	if err := writeSettings(&shown, current); err != nil {
		t.Fatal(err)
	}

	_, err = changeReadSettings(workspace, read, core.SettingsChange{Artifact: "spikes", Storage: "local"})

	want := `the settings of project "feature-a" changed since they were read, and nothing was changed; these are the settings now:` +
		"\n" + strings.TrimSuffix(shown.String(), "\n")
	if err == nil || err.Error() != want {
		t.Errorf("changeReadSettings() from a stale read = %v, want %q", err, want)
	}
}
