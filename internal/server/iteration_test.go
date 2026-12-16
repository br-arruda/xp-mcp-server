package server_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestReadBacklogReturnsTheOpenIterationsWithWhatIsOpenAndTheCountsOfTheRest(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	var empty, backlog map[string]any
	callTool(t, session, "read_backlog", map[string]any{}, &empty)
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	for range 4 {
		callTool(t, session, "create_story", map[string]any{
			"iteration": 1, "title": "Story", "acceptance_criteria": "It works.", "points": 3, "theme": "Storage",
		}, &struct{}{})
	}
	changeStatus(t, session, 1, map[string]any{"status": "done"})
	changeStatus(t, session, 2, map[string]any{"status": "discarded", "reason": "Obsolete"})
	changeStatus(t, session, 3, map[string]any{"status": "in_progress"})

	callTool(t, session, "read_backlog", map[string]any{"project": "feature-a"}, &backlog)

	if want := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{}}; !reflect.DeepEqual(empty, want) {
		t.Errorf("read_backlog without iterations returned %v, want %v", empty, want)
	}
	want := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{map[string]any{
		"number": float64(1), "title": "First", "done_items": float64(1), "discarded_items": float64(1),
		"items": []any{
			map[string]any{"type": "story", "number": float64(3), "title": "Story", "priority": "normal", "status": "in_progress", "points": float64(3)},
			map[string]any{"type": "story", "number": float64(4), "title": "Story", "priority": "normal", "status": "pending", "points": float64(3)},
		},
	}}}
	if !reflect.DeepEqual(backlog, want) {
		t.Errorf("read_backlog returned %v, want %v", backlog, want)
	}
}

func TestCloseIterationEndsAnIterationWithADiscardedItemGivenTheReason(t *testing.T) {
	session := newSession(t)
	opened := callToolError(t, session, "close_iteration", map[string]any{"number": 1})
	changeStatus(t, session, 1, map[string]any{"status": "discarded", "reason": "Obsolete"})
	unexplained := callToolError(t, session, "close_iteration", map[string]any{"number": 1})

	var closed core.Iteration
	callTool(t, session, "close_iteration", map[string]any{"project": "feature-a", "number": "it01", "reason": "Story 1 was replaced by story 2."}, &closed)
	var backlog core.Backlog
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	late := callToolError(t, session, "create_story", map[string]any{"iteration": 1, "title": "Late", "acceptance_criteria": "It works."})

	for message, want := range map[string]string{
		opened: "story 1 (pending)", unexplained: `needs the argument "reason"`, late: "iteration 1 is closed since " + closed.ClosedAt,
	} {
		if !strings.Contains(message, want) {
			t.Errorf("a refusal is %q, want it to say %q", message, want)
		}
	}
	if closed.Number != 1 || closed.Status != "closed" || closed.Ending != "ended" || closed.ClosedAt == "" || closed.Reason != "Story 1 was replaced by story 2." {
		t.Errorf("close_iteration returned %+v, want iteration 1 ended, with its date and reason", closed)
	}
	if len(backlog.Iterations) != 0 || backlog.ClosedIterations != 1 {
		t.Errorf("read_backlog after the closing returned %+v, want no iteration and 1 closed", backlog)
	}
}

func TestTheIterationsAreReadOpenAndClosedWithNothingOfADeletedItem(t *testing.T) {
	session, checkout := newSessionIn(t)
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "Secret", "acceptance_criteria": "Hidden."}, &struct{}{})
	changeStatus(t, session, 1, map[string]any{"status": "done"})
	deleteAtTheCommandLine(t, checkout, "2")
	callTool(t, session, "close_iteration", map[string]any{"number": 1}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"title": "Second"}, &struct{}{})
	callTool(t, session, "create_spike", map[string]any{"iteration": 2, "title": "Next", "uncertainties": "Why?", "time_box": "2h"}, &struct{}{})

	var iterations core.Iterations
	var closed, open core.WholeIteration
	callTool(t, session, "read_iterations", map[string]any{}, &iterations)
	callTool(t, session, "read_iteration", map[string]any{"number": 1}, &closed)
	callTool(t, session, "read_iteration", map[string]any{"project": "feature-a", "number": 2}, &open)
	unknown := callToolError(t, session, "read_iteration", map[string]any{"number": 9})

	listed := iterations.Iterations
	if len(listed) != 2 || listed[0].Ending != "finished" || listed[0].DoneItems != 1 || listed[0].DiscardedItems != 0 ||
		listed[1].Status != "open" || listed[1].PendingItems != 1 {
		t.Errorf("read_iterations returned %+v, want one finished and one open with their counts", iterations)
	}
	if want := []core.ListedItem{{Iteration: 1, BacklogItem: core.BacklogItem{Type: "story", Number: 1, Title: "Only", Status: "done", Priority: "normal"}}}; closed.Title != "First" || closed.ClosedAt == "" || !reflect.DeepEqual(closed.Items, want) {
		t.Errorf("read_iteration 1 returned %+v, want it closed with the items %+v", closed, want)
	}
	if want := []core.ListedItem{{Iteration: 2, BacklogItem: core.BacklogItem{Type: "spike", Number: 3, Title: "Next", Status: "pending", Priority: "normal", TimeBox: "2h"}}}; open.Status != "open" || !reflect.DeepEqual(open.Items, want) {
		t.Errorf("read_iteration 2 returned %+v, want it open with the items %+v", open, want)
	}
	if want := `iteration 9 does not exist in project "feature-a"`; unknown != want {
		t.Errorf("read_iteration 9 error = %q, want %q", unknown, want)
	}
	answered, err := json.Marshal([]any{iterations, closed})
	if err != nil || strings.Contains(string(answered), "Secret") || strings.Contains(string(answered), "deleted") {
		t.Errorf("the answers are %s (%v), want nothing of the deleted story 2", answered, err)
	}
}
