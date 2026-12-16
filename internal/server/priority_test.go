package server_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestThePriorityAndWhatAnItemDependsOnAreGivenAndChangedByTheTools(t *testing.T) {
	session := newSession(t)
	var story, spike, changed, cleared core.Item
	callTool(t, session, "create_story", map[string]any{
		"iteration": 1, "title": "a", "acceptance_criteria": "a", "priority": "high", "depends_on": []any{1, "S001"},
	}, &story)
	callTool(t, session, "create_spike", map[string]any{
		"iteration": 1, "title": "a", "uncertainties": "a", "time_box": "2h", "priority": "low", "depends_on": []any{2},
	}, &spike)
	callTool(t, session, "change_item", map[string]any{
		"number": 2, "version": story.Version, "priority": "low", "depends_on": []any{"K003"},
	}, &changed)
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": changed.Version, "priority": "", "depends_on": []any{}}, &cleared)

	if story.Priority != "high" || !reflect.DeepEqual(story.DependsOn, []int{1}) || spike.Priority != "low" || !reflect.DeepEqual(spike.DependsOn, []int{2}) {
		t.Errorf("created %+v and %+v, want what was given", story, spike)
	}
	if changed.Priority != "low" || !reflect.DeepEqual(changed.DependsOn, []int{3}) || cleared.Priority != "" || cleared.DependsOn != nil {
		t.Errorf("changed to %+v and then %+v, want what was given and then neither", changed, cleared)
	}
	refusal := callToolError(t, session, "change_item", map[string]any{"number": 2, "version": cleared.Version, "priority": "urgent"})
	if !strings.Contains(refusal, "write high, normal or low") {
		t.Errorf("change_item error = %q, want the accepted priorities", refusal)
	}
}

func TestChangeItemStatusWarnsOfAnItemStartedBeforeWhatItDependsOn(t *testing.T) {
	session := newSession(t)
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "a", "acceptance_criteria": "a", "depends_on": []any{1}}, &struct{}{})

	started := changeStatus(t, session, 2, map[string]any{"status": "in_progress"})

	if started.Status != "in_progress" || !strings.Contains(started.Warning, "before what it depends on is done: 1") {
		t.Errorf("change_item_status returned %+v, want it started, with a warning", started)
	}
}
