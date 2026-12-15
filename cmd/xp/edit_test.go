package main

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const changedElsewhere = `story "1" changed since it was read, and nothing was changed; this is the story now:` + "\n" +
	"Story 1: Changed elsewhere\nIteration: 1\nStatus: pending\nAcceptance criteria:\n  - It works."

func TestAChangeFromAStaleReadIsRefusedShowingTheItemAsItIsNow(t *testing.T) {
	workspace, read := storyChangedElsewhere(t)

	_, err := changeItem(workspace, read, core.ItemChange{Label: "1", Title: "Mine"})

	if err == nil || err.Error() != changedElsewhere {
		t.Errorf("changeItem() from a stale read = %v, want %q", err, changedElsewhere)
	}
	if story, _ := workspace.ReadItem(core.ItemLabels{Label: "1"}); story.Title != "Changed elsewhere" {
		t.Errorf("story after the refused change = %+v, want the title written elsewhere", story)
	}
}

func TestAMoveOrAStatusChangeFromAStaleReadIsRefusedShowingTheItemAsItIsNow(t *testing.T) {
	workspace, read := storyChangedElsewhere(t)

	_, moved := changePosition(workspace, read, core.ItemMove{Label: "1"})
	_, started := changeItemStatus(workspace, read, core.StatusChange{Label: "1", Status: "in_progress"})

	for name, err := range map[string]error{"changePosition()": moved, "changeItemStatus()": started} {
		if err == nil || err.Error() != changedElsewhere {
			t.Errorf("%s from a stale read = %v, want %q", name, err, changedElsewhere)
		}
	}
	if story, _ := workspace.ReadItem(core.ItemLabels{Label: "1"}); story.Status != "pending" {
		t.Errorf("story after the refused changes = %+v, want it still pending", story)
	}
}

func storyChangedElsewhere(t *testing.T) (core.Workspace, core.Item) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	workspace, err := core.OpenWorkspace(gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	read, err := workspace.CreateStory(core.NewItem{
		Iteration: "1", Label: "1", Title: "Story one", Document: map[string]any{"acceptance_criteria": []any{"It works."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ChangeItem(core.ItemChange{Label: "1", Version: read.Version, Title: "Changed elsewhere"}); err != nil {
		t.Fatal(err)
	}
	return workspace, read
}
