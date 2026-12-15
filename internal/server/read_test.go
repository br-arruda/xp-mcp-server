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

	if want := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{}}; !reflect.DeepEqual(empty, want) {
		t.Errorf("read_backlog without iterations returned %v, want %v", empty, want)
	}
	want := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{map[string]any{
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

func TestEveryAnswerOfAnItemCarriesTheVersionOfWhatItHoldsAndTheVersionChangesWithIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	var created, read, readAgain, started, readAfterStart item
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Versioned",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}, "points": 3},
	}, &created)

	callTool(t, session, "read_item", map[string]any{"label": "1"}, &read)
	callTool(t, session, "read_item", map[string]any{"label": "1"}, &readAgain)
	callTool(t, session, "change_item_status", map[string]any{"label": "1", "version": read.Version, "status": "in_progress"}, &started)
	callTool(t, session, "read_item", map[string]any{"label": "1"}, &readAfterStart)

	if created.Version == "" || read.Version != created.Version || readAgain.Version != created.Version {
		t.Errorf("versions of the creation and two reads = %q, %q, %q, want one and the same, not empty",
			created.Version, read.Version, readAgain.Version)
	}
	if started.Version == "" || started.Version == created.Version || readAfterStart.Version != started.Version {
		t.Errorf("versions before the start, of the start and of the read after it = %q, %q, %q, want a new one after the start",
			created.Version, started.Version, readAfterStart.Version)
	}
}
