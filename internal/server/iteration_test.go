package server_test

import (
	"encoding/json"
	"maps"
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
			"iteration": 1, "title": "Story", "acceptance_criteria": "- [x] It works.", "points": 3, "theme": "Storage",
		}, &struct{}{})
	}
	changeStatus(t, session, 1, map[string]any{"status": "done"})
	changeStatus(t, session, 2, map[string]any{"status": "discarded", "reason": "Obsolete"})
	started := changeStatus(t, session, 3, map[string]any{"status": "in_progress"})

	callTool(t, session, "read_backlog", map[string]any{"project": "feature-a"}, &backlog)

	if want := map[string]any{"project": "feature-a"}; !reflect.DeepEqual(empty, want) {
		t.Errorf("read_backlog without iterations returned %v, want %v", empty, want)
	}
	want := map[string]any{"project": "feature-a", "next": float64(3), "iterations": []any{map[string]any{
		"number": float64(1), "title": "First", "done_items": float64(1), "points": float64(9), "points_done": float64(3), "items_without_estimate": float64(0),
		"in_progress": []any{map[string]any{"number": float64(3), "title": "Story", "points": float64(3), "started_on": "laptop", "started_at": started.StartedAt}},
		"ready":       []any{map[string]any{"number": float64(4), "title": "Story", "points": float64(3)}},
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
	late := callToolError(t, session, "create_story", map[string]any{"iteration": 1, "title": "Late", "acceptance_criteria": "- [x] It works."})

	for message, want := range map[string]string{
		opened: "story 1 (pending)", unexplained: `needs the argument "reason"`, late: "iteration 1 is closed since " + core.LocalTime(closed.ClosedAt),
	} {
		if !strings.Contains(message, want) {
			t.Errorf("a refusal is %q, want it to say %q", message, want)
		}
	}
	if closed.Number != 1 || closed.Status != "closed" || closed.Ending != "ended" || closed.ClosedAt == "" || closed.Reason != "Story 1 was replaced by story 2." {
		t.Errorf("close_iteration returned %+v, want iteration 1 ended, with its date and reason", closed)
	}
	if len(backlog.Iterations) != 0 {
		t.Errorf("read_backlog after the closing returned %+v, want no iteration and 1 closed", backlog)
	}
}

func TestChangeIterationChangesTheTitleOfAnOpenIterationOnly(t *testing.T) {
	session := newSession(t)

	var changed core.Iteration
	callTool(t, session, "change_iteration", map[string]any{"number": 1, "title": "Renamed"}, &changed)
	untitled := callToolError(t, session, "change_iteration", map[string]any{"number": 1})
	changeStatus(t, session, 1, map[string]any{"status": "done"})
	callTool(t, session, "close_iteration", map[string]any{"number": 1}, &struct{}{})
	closed := callToolError(t, session, "change_iteration", map[string]any{"project": "feature-a", "number": "it01", "title": "Late"})

	if changed.Number != 1 || changed.Title != "Renamed" || changed.Status != "open" {
		t.Errorf("change_iteration returned %+v, want iteration 1 open with the new title", changed)
	}
	for message, want := range map[string]string{
		untitled: `the iteration is missing the field "title"`, closed: "only the text of a closed iteration still changes",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("a refusal is %q, want it to say %q", message, want)
		}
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
	if want := []core.ListedItem{{Iteration: 1, Status: "done", Type: "story", Priority: "normal", ItemLine: core.ItemLine{Number: 1, Title: "Only"}}}; closed.Title != "First" || closed.ClosedAt == "" || !reflect.DeepEqual(closed.Items, want) {
		t.Errorf("read_iteration 1 returned %+v, want it closed with the items %+v", closed, want)
	}
	if want := []core.ListedItem{{Iteration: 2, Status: "pending", Type: "spike", Priority: "normal", ItemLine: core.ItemLine{Number: 3, Title: "Next", TimeBox: "2h"}}}; open.Status != "open" || !reflect.DeepEqual(open.Items, want) {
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

func TestReadIterationAnswersTheSectionsAskedForOfEachItemInTheOrderInWhichTheyWereDoneAndNoTracks(t *testing.T) {
	session := newSession(t)
	for _, title := range []string{"Second", "Third"} {
		callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": title, "acceptance_criteria": "- [x] It works."}, &struct{}{})
	}
	changeStatus(t, session, 2, map[string]any{"status": "done", "decisions": "- Files.", "result": "It reads."})
	changeStatus(t, session, 1, map[string]any{"status": "done", "decisions": "none", "result": "It writes."})

	var read, usual map[string]any
	callTool(t, session, "read_iteration", map[string]any{"number": 1, "item_sections": "decisions,result"}, &read)
	callTool(t, session, "read_iteration", map[string]any{"number": 1}, &usual)
	unknown := callToolError(t, session, "read_iteration", map[string]any{"number": 1, "item_sections": "outcome"})

	item := func(number float64, title, status string, sections map[string]any) any {
		all := map[string]any{"number": number, "title": title, "type": "story", "priority": "normal", "iteration": 1.0, "status": status}
		maps.Copy(all, sections)
		return all
	}
	want := []any{
		item(2, "Second", "done", map[string]any{"decisions": "- Files.", "result": "It reads."}),
		item(1, "Only", "done", map[string]any{"decisions": "none", "result": "It writes."}),
		item(3, "Third", "pending", map[string]any{"missing_sections": []any{"decisions", "result"}}),
	}
	if !reflect.DeepEqual(read["items"], want) || read["tracks"] != nil {
		t.Errorf("read_iteration with item_sections returned %v, want the items %v and no tracks", read, want)
	}
	if usual["tracks"] == nil || !reflect.DeepEqual(usual["items"].([]any)[0], item(3, "Third", "pending", nil)) {
		t.Errorf("read_iteration returned %v, want the open story first, with no section, and the tracks", usual)
	}
	if want := `no story, spike or bug chosen has a section "outcome"; they have "Acceptance criteria", "Decisions", "Result"`; unknown != want {
		t.Errorf("read_iteration of a section that no item has: error %q, want %q", unknown, want)
	}
}

func TestAnIterationAnswersThePointsOfItsStoriesWithTheDoneApartLeavingOutTheDiscardedAndCountingWhatHasNoEstimate(t *testing.T) {
	session := newSession(t)
	for _, points := range []int{5, 8, 3} {
		callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "Estimated", "acceptance_criteria": "- [x] It works.", "points": points}, &struct{}{})
	}
	callTool(t, session, "create_bug", map[string]any{"iteration": 1, "title": "Broken", "evidence": "It fails."}, &struct{}{})
	callTool(t, session, "create_spike", map[string]any{"iteration": 1, "title": "Unknown", "uncertainties": "Why?", "time_box": "2h"}, &struct{}{})
	changeStatus(t, session, 2, map[string]any{"status": "done"})
	changeStatus(t, session, 3, map[string]any{"status": "in_progress"})
	changeStatus(t, session, 4, map[string]any{"status": "discarded", "reason": "Obsolete"})

	var iterations, iteration, backlog map[string]any
	callTool(t, session, "read_iterations", map[string]any{}, &iterations)
	callTool(t, session, "read_iteration", map[string]any{"number": 1}, &iteration)
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	want := map[string]any{"points": 13.0, "points_done": 5.0, "items_without_estimate": 1.0}
	for tool, answered := range map[string]map[string]any{
		"read_iterations": iterations["iterations"].([]any)[0].(map[string]any), "read_iteration": iteration,
		"read_backlog": backlog["iterations"].([]any)[0].(map[string]any),
	} {
		for field, value := range want {
			if answered[field] != value {
				t.Errorf("%s answered %s = %v, want %v", tool, field, answered[field], value)
			}
		}
	}
}
