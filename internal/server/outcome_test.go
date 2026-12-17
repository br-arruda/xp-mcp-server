package server_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheDecisionsAreWrittenWhenTheyAreTakenAndDoneAsksOnlyForWhatIsNotThere(t *testing.T) {
	session := newSession(t)
	version := readItem(t, session, 1).Version
	for missing, outcome := range map[string]map[string]any{
		`concluding a story needs the argument "result"`:    {"decisions": "none"},
		`concluding a story needs the argument "decisions"`: {"result": "It is kept."},
		`needs the argument "decisions": each`:              {"decisions": "\n", "result": "It is kept."},
		`goes to "main"`:                                    {"decisions": "none", "result": "https://example.com/acme/sample/blob/main/a.go"},
	} {
		outcome["number"], outcome["version"], outcome["status"] = 1, version, "done"
		if refused := callToolError(t, session, "change_item_status", outcome); !strings.Contains(refused, missing) {
			t.Errorf("change_item_status to done error = %q, want one with %q", refused, missing)
		}
	}

	var decided, done core.Item
	callTool(t, session, "change_item", map[string]any{"number": 1, "version": version, "decisions": "- Files, because an editor opens them."}, &decided)
	callTool(t, session, "change_item_status", map[string]any{"number": 1, "version": decided.Version, "status": "done", "result": "It is kept."}, &done)

	if done.Status != "done" || done.Decisions != "- Files, because an editor opens them." || done.Result != "It is kept." || !reflect.DeepEqual(readItem(t, session, 1), done) {
		t.Errorf("change_item_status returned %+v, want it done with what was decided and its result", done)
	}
}
