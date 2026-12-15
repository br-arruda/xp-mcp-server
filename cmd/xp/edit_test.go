package main

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAChangeFromAStaleReadIsRefusedShowingTheItemAsItIsNow(t *testing.T) {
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

	_, err = changeItem(workspace, read, core.ItemChange{Label: "1", Title: "Mine"})

	want := `story "1" changed since it was read, and nothing was changed; this is the story now:` + "\n" +
		"Story 1: Changed elsewhere\nIteration: 1\nStatus: pending\nAcceptance criteria:\n  - It works."
	if err == nil || err.Error() != want {
		t.Errorf("changeItem() from a stale read = %v, want %q", err, want)
	}
	if story, _ := workspace.ReadItem(core.ItemLabels{Label: "1"}); story.Title != "Changed elsewhere" {
		t.Errorf("story after the refused change = %+v, want the title written elsewhere", story)
	}
}
