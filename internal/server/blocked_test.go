package server_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestChangeItemBlocksAnItemThatTheBacklogThenHasApartAndTheStartRefuses(t *testing.T) {
	session := newSession(t)
	read := readItem(t, session, 1)
	var blocked, free core.Item
	var backlog core.Backlog
	var iteration core.WholeIteration

	callTool(t, session, "change_item", map[string]any{"number": 1, "version": read.Version, "blocked": "The service is down"}, &blocked)
	callTool(t, session, "read_backlog", nil, &backlog)
	callTool(t, session, "read_iteration", map[string]any{"number": 1}, &iteration)
	refused := callToolError(t, session, "change_item_status", map[string]any{"number": 1, "version": blocked.Version, "status": "in_progress"})
	blank := callToolError(t, session, "change_item", map[string]any{"number": 1, "version": blocked.Version, "blocked": " "})
	callTool(t, session, "change_item", map[string]any{"number": 1, "version": blocked.Version, "blocked": ""}, &free)

	if blocked.Blocked != "The service is down" || blocked.BlockedAt == "" || blocked.Status != "pending" {
		t.Errorf("change_item returned %+v, want the block", blocked)
	}
	if group := backlog.Iterations[0].Blocked; backlog.Next != 0 || len(group) != 1 || group[0].Blocked != "The service is down" || group[0].BlockedAt != blocked.BlockedAt {
		t.Errorf("read_backlog returned %+v, want the story only under blocked, with the reason", backlog)
	}
	if iteration.Items[0].Blocked != "The service is down" {
		t.Errorf("read_iteration returned %+v, want the reason", iteration.Items)
	}
	if !strings.Contains(refused, "story 1 is blocked: The service is down (since ") {
		t.Errorf("change_item_status error = %q, want the reason", refused)
	}
	if !strings.Contains(blank, `a block needs a reason in the argument "blocked"`) {
		t.Errorf("change_item with a blank reason error = %q, want what is missing", blank)
	}
	if free.Blocked != "" || free.BlockedAt != "" {
		t.Errorf("change_item returned %+v, want no block", free)
	}
}
