package server_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheTagsOfAnItemAreGivenAndChangedByTheTools(t *testing.T) {
	session := newSession(t)
	var story, spike, bug, changed, cleared core.Item
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "a", "acceptance_criteria": "a", "tags": []any{"CLI", "docs", "cli"}}, &story)
	callTool(t, session, "create_spike", map[string]any{"iteration": 1, "title": "a", "uncertainties": "a", "time_box": "2h", "tags": []any{"api"}}, &spike)
	callTool(t, session, "create_bug", map[string]any{"iteration": 1, "title": "a", "evidence": "a", "tags": []any{"ux"}}, &bug)
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": story.Version, "tags": []any{"docs", "perf"}}, &changed)
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": changed.Version, "tags": []any{}}, &cleared)
	var backlog map[string]any
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	if !reflect.DeepEqual(story.Tags, []string{"cli", "docs"}) || !reflect.DeepEqual(spike.Tags, []string{"api"}) || !reflect.DeepEqual(bug.Tags, []string{"ux"}) {
		t.Errorf("created %+v, %+v and %+v, want the tags given, in lower case and each once", story, spike, bug)
	}
	if !reflect.DeepEqual(changed.Tags, []string{"docs", "perf"}) || cleared.Tags != nil {
		t.Errorf("changed to %+v and then %+v, want what was given and then none", changed, cleared)
	}
	if answered, err := json.Marshal(backlog); err != nil || !strings.Contains(string(answered), `"tags":["api"]`) {
		t.Errorf("read_backlog answered %v, want the tags of the spike", backlog)
	}
	refusal := callToolError(t, session, "change_item", map[string]any{"number": 3, "version": spike.Version, "tags": []any{"two words"}})
	if !strings.Contains(refusal, `"two words" is not a tag`) {
		t.Errorf("change_item error = %q, want the tag refused", refusal)
	}
}
