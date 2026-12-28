package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnItemWithNoIterationIsInTheBacklogUntilItIsPlanned(t *testing.T) {
	session := newSession(t)
	created := map[string]any{}
	callTool(t, session, "create_story", map[string]any{"title": "Two"}, &created)
	if _, hasIteration := created["iteration"]; hasIteration || created["status"] != "pending" {
		t.Errorf("create_story answered %v, want no iteration", created)
	}
	for _, tool := range []string{"create_story", "create_spike", "create_bug"} {
		answered := map[string]any{}
		callTool(t, session, tool, map[string]any{"title": "Three"}, &answered)
		if want := fmt.Sprintf("it is in the backlog; to plan it, xp move --iteration <number> %v, or change_item_iteration", answered["number"]); answered["to_plan"] != want {
			t.Errorf("%s answered to_plan %q, want %q", tool, answered["to_plan"], want)
		}
	}
	planned := map[string]any{}
	callTool(t, session, "create_story", map[string]any{"title": "Four", "iteration": 1, "acceptance_criteria": "a"}, &planned)
	if toPlan, isThere := planned["to_plan"]; isThere {
		t.Errorf("create_story in an iteration answered to_plan %q, want none", toPlan)
	}

	refused := callToolError(t, session, "change_item_status", map[string]any{"number": 2, "version": created["version"], "status": "in_progress"})
	if !strings.Contains(refused, "it starts only in an iteration") || !strings.Contains(refused, "change_item_iteration") {
		t.Errorf("the refusal is %q, want how to plan the item", refused)
	}

	var item core.Item
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": created["version"], "acceptance_criteria": "- It works."}, &item)
	callTool(t, session, "change_item_iteration", map[string]any{"numbers": []int{2}, "iteration": 1}, &struct{}{})
	if item = readItem(t, session, 2); item.Iteration != 1 {
		t.Errorf("change_item_iteration answered %+v, want it in the iteration", item)
	}
	back := map[string]any{}
	callTool(t, session, "change_item_iteration", map[string]any{"numbers": []int{2}, "iteration": "backlog"}, &back)
	if _, hasIteration := back["iteration"]; hasIteration {
		t.Errorf("change_item_iteration answered %v, want no iteration", back)
	}
}

func TestALongBacklogIsAnsweredWithItsFirstItemsUnlessAllAreAskedFor(t *testing.T) {
	session := newSession(t)
	for n := range 21 {
		callTool(t, session, "create_story", map[string]any{"title": fmt.Sprint(n), "priority": map[bool]string{true: "high", false: "normal"}[n == 20]}, &struct{}{})
	}

	var backlog core.Backlog
	callTool(t, session, "read_backlog", nil, &backlog)
	if backlog.UnplannedItems != 21 || len(backlog.Unplanned) != 20 || backlog.Unplanned[0].Number != 22 || backlog.Next != 1 {
		t.Errorf("read_backlog answered %+v, want the first 20 of 21", backlog)
	}
	if want := "only the first 20 are here; to see all, give unplanned all"; backlog.UnplannedCut != want {
		t.Errorf("unplanned_cut = %q, want %q", backlog.UnplannedCut, want)
	}

	backlog = core.Backlog{}
	callTool(t, session, "read_backlog", map[string]any{"unplanned": "all"}, &backlog)
	if len(backlog.Unplanned) != 21 || backlog.UnplannedCut != "" {
		t.Errorf("read_backlog answered %d items and %q, want all", len(backlog.Unplanned), backlog.UnplannedCut)
	}
	if refused := callToolError(t, session, "read_backlog", map[string]any{"unplanned": "some"}); !strings.Contains(refused, `the argument "unplanned" is "some"; give all`) {
		t.Errorf("the refusal is %q", refused)
	}
}
