package server_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestCloseIterationEndsAnIterationWithADiscardedItemGivenTheReasonAndReadBacklogCountsItAsClosed(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	opened := callToolError(t, session, "close_iteration", map[string]any{"label": "1"})
	callTool(t, session, "change_item_status",
		map[string]any{"label": "1", "version": versionOf(t, session, "1"), "status": "discarded", "reason": "Obsolete"}, &struct{}{})
	unexplained := callToolError(t, session, "close_iteration", map[string]any{"label": "1"})
	var closed struct {
		Label    string `json:"label"`
		Status   string `json:"status"`
		ClosedAt string `json:"closed_at"`
		Ending   string `json:"ending"`
		Reason   string `json:"reason"`
	}

	callTool(t, session, "close_iteration",
		map[string]any{"project": "feature-a", "label": "1", "reason": "Story 1 was replaced by story 2."}, &closed)
	var backlog struct {
		Iterations       []any `json:"iterations"`
		ClosedIterations int   `json:"closed_iterations"`
	}
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	late := callToolError(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "2", "title": "Late", "document": map[string]any{"acceptance_criteria": []any{"It works."}},
	})

	if want := `story "1" (pending)`; !strings.Contains(opened, want) {
		t.Errorf("close_iteration with a pending story answered %q, want it to name %s", opened, want)
	}
	if want := `needs the argument "reason"`; !strings.Contains(unexplained, want) {
		t.Errorf("close_iteration without a reason answered %q, want it to say it %s", unexplained, want)
	}
	if closed.Label != "1" || closed.Status != "closed" || closed.Ending != "ended" || closed.ClosedAt == "" ||
		closed.Reason != "Story 1 was replaced by story 2." {
		t.Errorf("close_iteration returned %+v, want iteration 1 closed, ended, with its date and reason", closed)
	}
	if len(backlog.Iterations) != 0 || backlog.ClosedIterations != 1 {
		t.Errorf("read_backlog after the closing returned %+v, want no iteration and 1 closed", backlog)
	}
	if want := `iteration "1" is closed since ` + closed.ClosedAt; !strings.Contains(late, want) {
		t.Errorf("create_story in the closed iteration answered %q, want it to say %s", late, want)
	}
}
