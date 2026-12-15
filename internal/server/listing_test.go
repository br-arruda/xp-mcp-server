package server_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestReadIterationsListsEveryIterationOpenAndClosedWithItsCountsAndNothingOfADeletedItem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := connect(t, checkout)
	iterationsWithADeletedItem(t, session, checkout)

	var answered map[string]any
	callTool(t, session, "read_iterations", map[string]any{}, &answered)

	iterations, _ := answered["iterations"].([]any)
	var summary []string
	for _, each := range iterations {
		iteration, _ := each.(map[string]any)
		summary = append(summary, strings.Join([]string{
			iteration["label"].(string), iteration["status"].(string), jsonText(t, iteration["ending"]),
			jsonText(t, iteration["pending_items"]), jsonText(t, iteration["done_items"]),
		}, " "))
	}
	if want := []string{`1 closed "finished" 0 1`, `2 open null 1 0`}; answered["project"] != "feature-a" || !reflect.DeepEqual(summary, want) {
		t.Errorf("read_iterations returned %v, want the project and the iterations %q (label, status, ending, pending, done)", answered, want)
	}
	assertNothingOfTheDeletedItem(t, "read_iterations", answered)
}

func TestReadIterationReturnsOneIterationWholeWithItsItemsAndNeverADeletedOne(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := connect(t, checkout)
	iterationsWithADeletedItem(t, session, checkout)

	var closed, open map[string]any
	callTool(t, session, "read_iteration", map[string]any{"label": "1"}, &closed)
	callTool(t, session, "read_iteration", map[string]any{"project": "feature-a", "label": "2"}, &open)
	unknown := callToolError(t, session, "read_iteration", map[string]any{"label": "9"})

	if closed["project"] != "feature-a" || closed["title"] != "First" || closed["status"] != "closed" ||
		closed["ending"] != "finished" || closed["closed_at"] == nil || closed["created_at"] == nil {
		t.Errorf("read_iteration 1 returned %v, want the closed iteration with its dates and how it ended", closed)
	}
	wantItems := []any{map[string]any{"iteration": "1", "type": "story", "label": "1", "title": "Only", "status": "done"}}
	if !reflect.DeepEqual(closed["items"], wantItems) {
		t.Errorf("read_iteration 1 items = %v, want %v", closed["items"], wantItems)
	}
	wantItems = []any{map[string]any{"iteration": "2", "type": "spike", "label": "S1", "title": "Next", "status": "pending", "time_box": "2h"}}
	if open["status"] != "open" || !reflect.DeepEqual(open["items"], wantItems) {
		t.Errorf("read_iteration 2 returned %v, want it open with the items %v", open, wantItems)
	}
	if want := `iteration "9" does not exist in project "feature-a"`; unknown != want {
		t.Errorf("read_iteration 9 error = %q, want %q", unknown, want)
	}
	assertNothingOfTheDeletedItem(t, "read_iteration", closed)
}

func iterationsWithADeletedItem(t *testing.T, session *mcp.ClientSession, checkout string) {
	t.Helper()
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "2", "title": "Secret", "document": map[string]any{"acceptance_criteria": []any{"Hidden."}},
	}, &struct{}{})
	callTool(t, session, "change_item_status", map[string]any{"label": "1", "version": versionOf(t, session, "1"), "status": "done"}, &struct{}{})
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "2"}); err != nil {
		t.Fatal(err)
	}
	callTool(t, session, "close_iteration", map[string]any{"label": "1"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "2", "title": "Second"}, &struct{}{})
	callTool(t, session, "create_spike", map[string]any{"iteration": "2", "label": "S1", "title": "Next", "document": spikeDocument()}, &struct{}{})
}

func assertNothingOfTheDeletedItem(t *testing.T, tool string, answered map[string]any) {
	t.Helper()
	if text := jsonText(t, answered); strings.Contains(text, "Secret") || strings.Contains(text, `"label":"2","status"`) ||
		strings.Contains(text, "deleted") {
		t.Errorf("%s returned %s, want nothing of the deleted story 2", tool, text)
	}
}

func jsonText(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
