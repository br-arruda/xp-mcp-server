package server_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheToolsMarkAnItemForRefinementAndTakeTheMarkAway(t *testing.T) {
	session := newSession(t)
	for number, tool := range map[string]string{"story": "create_story", "spike": "create_spike", "bug": "create_bug"} {
		created := map[string]any{}
		callTool(t, session, tool, map[string]any{"title": "Two", "iteration": 1, "needs_refinement": true, "priority": "high"}, &created)
		if created["needs_refinement"] != true || created["title"] != "Two" {
			t.Errorf("the %s created is %v, want the mark apart from the title", number, created)
		}
	}

	var backlog core.Backlog
	callTool(t, session, "read_backlog", nil, &backlog)
	if backlog.Next == 1 || !backlog.NextIsRefinement {
		t.Errorf("read_backlog answered %+v, want a refinement next", backlog)
	}
	var item core.Item
	callTool(t, session, "read_item", map[string]any{"number": 1}, &item)
	callTool(t, session, "change_item", map[string]any{"number": 1, "version": item.Version, "needs_refinement": true}, &item)
	if !item.NeedsRefinement {
		t.Errorf("change_item answered %+v, want the mark", item)
	}
	refused := callToolError(t, session, "change_item_status", map[string]any{"number": 1, "version": item.Version, "status": "in_progress"})
	if !strings.Contains(refused, `refine it first`) || !strings.Contains(refused, `change_item with "needs_refinement" false`) {
		t.Errorf("the refusal is %q, want how to take the mark away", refused)
	}
	item = core.Item{}
	callTool(t, session, "read_item", map[string]any{"number": 1}, &item)
	version := item.Version
	item = core.Item{}
	callTool(t, session, "change_item", map[string]any{"number": 1, "version": version, "needs_refinement": false}, &item)
	if item.NeedsRefinement {
		t.Errorf("change_item answered %+v, want no mark", item)
	}
}
