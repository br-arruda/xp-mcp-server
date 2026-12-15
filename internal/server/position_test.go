package server_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestChangeItemPositionMovesAnItemToAnotherIterationAndReadBacklogShowsBothInTheirNewOrder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	for _, iteration := range []string{"1", "2"} {
		callTool(t, session, "create_iteration", map[string]any{"label": iteration, "title": "Iteration " + iteration}, &struct{}{})
	}
	for label, iteration := range map[string]string{"1": "1", "2": "1", "3": "2"} {
		callTool(t, session, "create_story", map[string]any{
			"iteration": iteration, "label": label, "title": "Story " + label,
			"document": map[string]any{"acceptance_criteria": []any{"It works."}},
		}, &struct{}{})
	}
	var moved item

	callTool(t, session, "change_item_position",
		map[string]any{"label": "1", "version": versionOf(t, session, "1"), "iteration": "2", "before": "3"}, &moved)
	var backlog struct {
		Iterations []struct {
			Label string `json:"label"`
			Items []struct {
				Label string `json:"label"`
			} `json:"items"`
		} `json:"iterations"`
	}
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	if moved.Label != "1" || moved.Iteration != "2" || moved.Version == "" {
		t.Errorf("change_item_position returned %+v, want story 1 in iteration 2 with its version", moved)
	}
	order := map[string]string{}
	for _, iteration := range backlog.Iterations {
		var labels []string
		for _, listed := range iteration.Items {
			labels = append(labels, listed.Label)
		}
		order[iteration.Label] = strings.Join(labels, " ")
	}
	if want := map[string]string{"1": "2", "2": "1 3"}; !reflect.DeepEqual(order, want) {
		t.Errorf("read_backlog after the move listed %v, want %v", order, want)
	}
}
