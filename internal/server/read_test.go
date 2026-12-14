package server_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestReadBacklogReturnsTheOpenIterationsWithTheirStoriesAndNothingElseOfTheDocument(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	var empty map[string]any
	callTool(t, session, "read_backlog", map[string]any{}, &empty)
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Estimated",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}, "points": 3, "theme": "Storage"},
	}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "2", "title": "Unestimated",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}},
	}, &struct{}{})

	var backlog map[string]any
	callTool(t, session, "read_backlog", map[string]any{"project": "feature-a"}, &backlog)

	if want := map[string]any{"project": "feature-a", "iterations": []any{}}; !reflect.DeepEqual(empty, want) {
		t.Errorf("read_backlog without iterations returned %v, want %v", empty, want)
	}
	want := map[string]any{"project": "feature-a", "iterations": []any{map[string]any{
		"label": "1", "title": "First", "done_items": float64(0), "discarded_items": float64(0),
		"items": []any{
			map[string]any{"type": "story", "label": "1", "title": "Estimated", "status": "pending", "points": float64(3)},
			map[string]any{"type": "story", "label": "2", "title": "Unestimated", "status": "pending"},
		},
	}}}
	if !reflect.DeepEqual(backlog, want) {
		t.Errorf("read_backlog returned %v, want %v", backlog, want)
	}
}

func TestReadItemReturnsTheWholeStoryNamedByItsLabelAlone(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	var created item
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "14a", "title": "Whole",
		"document": map[string]any{"acceptance_criteria": []any{"It is read."}, "risk": map[string]any{"level": "high"}},
	}, &created)

	var read item
	callTool(t, session, "read_item", map[string]any{"label": "14a"}, &read)

	if !reflect.DeepEqual(read, created) {
		t.Errorf("read_item returned %+v, want %+v", read, created)
	}
}
