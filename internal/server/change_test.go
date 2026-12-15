package server_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestChangeItemChangesOnlyTheTitleAndTheFieldsGivenAndAnswersTheItemWithItsNewVersion(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Before",
		"document": map[string]any{
			"acceptance_criteria": []any{"It works."}, "points": 3, "theme": "Storage",
			"risk": map[string]any{"level": "high"},
		},
	}, &struct{}{})
	var started, changed, read item
	callTool(t, session, "change_item_status",
		map[string]any{"label": "1", "version": versionOf(t, session, "1"), "status": "in_progress", "by": "agent 7"}, &started)

	callTool(t, session, "change_item", map[string]any{
		"label": "1", "version": started.Version, "title": "After",
		"document": map[string]any{"points": 5, "origin": "Review"},
	}, &changed)
	callTool(t, session, "read_item", map[string]any{"label": "1"}, &read)

	want := started
	want.Title, want.UpdatedAt, want.Version = "After", changed.UpdatedAt, changed.Version
	want.Document = map[string]any{
		"acceptance_criteria": []any{"It works."}, "points": float64(5), "theme": "Storage", "origin": "Review",
		"risk": map[string]any{"level": "high"},
	}
	if changed.Version == started.Version || !reflect.DeepEqual(changed, want) {
		t.Errorf("change_item returned %+v, want %+v with a new version", changed, want)
	}
	if !reflect.DeepEqual(read, changed) {
		t.Errorf("read_item returned %+v, want %+v", read, changed)
	}
}

func TestChangeItemWithAStaleVersionIsRefusedAnsweringTheCurrentItemWithItsVersion(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	var seen, current item
	callTool(t, session, "read_item", map[string]any{"label": "1"}, &seen)
	callTool(t, session, "change_item", map[string]any{
		"label": "1", "version": seen.Version, "document": map[string]any{"points": 2},
	}, &struct{}{})

	refusal := callToolError(t, session, "change_item", map[string]any{
		"label": "1", "version": seen.Version, "title": "Lost",
	})
	callTool(t, session, "read_item", map[string]any{"label": "1"}, &current)

	if !strings.Contains(refusal, `story "1" changed since version `+seen.Version+" was read") {
		t.Errorf("change_item with a stale version error = %q, want one saying the story changed since it was read", refusal)
	}
	var answered item
	_, carried, _ := strings.Cut(refusal, "\n")
	if err := json.Unmarshal([]byte(carried), &answered); err != nil || !reflect.DeepEqual(answered, current) {
		t.Errorf("change_item with a stale version carried %q (%v), want the current story %+v", carried, err, current)
	}
}
