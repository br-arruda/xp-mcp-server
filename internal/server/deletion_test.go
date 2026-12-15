package server_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestNoToolDeletesOrRecoversAndAStatusChangeRefusesDeletedAsAnUnknownStatus(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	message := callToolError(t, session, "change_item_status",
		map[string]any{"label": "1", "version": versionOf(t, session, "1"), "status": "deleted"})

	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "delete") || strings.Contains(tool.Name, "recover") {
			t.Errorf("the server offers the tool %q, want no tool that deletes or recovers", tool.Name)
		}
		answered, err := json.Marshal(tool.OutputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(answered), "status_before_deletion") || strings.Contains(string(answered), "deleted_at") {
			t.Errorf("the tool %q advertises %s, want no field of a deletion, which no tool answers", tool.Name, answered)
		}
	}
	if want := `unknown story status "deleted"; use one of "pending", "in_progress", "done", "discarded"`; message != want {
		t.Errorf("change_item_status to deleted error = %q, want %q", message, want)
	}
}

func TestEveryToolAnswersOnlyThatTheLabelBelongsToADeletedItem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := connect(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "2", "title": "Kept", "document": map[string]any{"acceptance_criteria": []any{"It works."}},
	}, &struct{}{})
	version := versionOf(t, session, "1")
	kept := versionOf(t, session, "2")
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "1"}); err != nil {
		t.Fatal(err)
	}
	locked := `"1" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`
	document := map[string]any{"acceptance_criteria": []any{"It works."}}

	for _, call := range []struct {
		tool      string
		arguments map[string]any
	}{
		{"read_item", map[string]any{"label": "1"}},
		{"read_text", map[string]any{"label": "1"}},
		{"change_text", map[string]any{"label": "1", "text": "Lost.", "version": "e3b0c44298fc1c14"}},
		{"change_text", map[string]any{"label": "1", "text": "Lost.", "append": true}},
		{"change_item", map[string]any{"label": "1", "version": version, "title": "Renamed"}},
		{"change_item_status", map[string]any{"label": "1", "version": version, "status": "done"}},
		{"change_item_position", map[string]any{"label": "1", "version": version}},
		{"change_item_position", map[string]any{"label": "2", "version": kept, "before": "1"}},
		{"create_story", map[string]any{"iteration": "1", "label": "1", "title": "Again", "document": document}},
		{"create_spike", map[string]any{"iteration": "1", "label": "1", "title": "Again", "document": spikeDocument()}},
	} {
		if message := callToolError(t, session, call.tool, call.arguments); message != locked {
			t.Errorf("%s %v error = %q, want %q", call.tool, call.arguments, message, locked)
		}
	}
	var backlog core.Backlog
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	if items := backlog.Iterations[0].Items; len(items) != 1 || items[0].Label != "2" {
		t.Errorf("read_backlog items = %+v, want only the story not deleted", items)
	}
}
