package server_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheToolsTakeTheCodeOfASpikeAndAnswerWhereItIsAndTheBacklogDoesNot(t *testing.T) {
	session := newSession(t)
	var created, changed, concluded, beside core.Item
	callTool(t, session, "create_spike", map[string]any{"iteration": 1, "title": "Branch", "uncertainties": "a", "time_box": "1h"}, &created)
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": created.Version, "code": "spike/probe@1a2b3c4"}, &changed)
	var backlog map[string]any
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	callTool(t, session, "change_item_status", map[string]any{
		"number": 2, "version": changed.Version, "status": "done", "findings": "It does.", "decisions": "none", "result": "It is kept.", "code": "spike/probe@5d6e7f8:old",
	}, &concluded)
	callTool(t, session, "create_spike", map[string]any{"iteration": 1, "title": "Beside", "uncertainties": "a", "time_box": "1h"}, &beside)
	gittest.WriteFile(t, filepath.Join(filepath.Dir(beside.Path), "main.go"), "package probe\n")

	if changed.Code == nil || changed.Code.Commit != "1a2b3c4" || concluded.Code == nil || concluded.Code.Commit != "5d6e7f8" || concluded.Code.Folder != "old" {
		t.Errorf("change_item answered the code %+v and change_item_status %+v, want the one given to each", changed.Code, concluded.Code)
	}
	if read := readItem(t, session, 2); !reflect.DeepEqual(read.Code, concluded.Code) {
		t.Errorf("read_item answered the code %+v, want %+v", read.Code, concluded.Code)
	}
	if read := readItem(t, session, 3); read.Code == nil || read.Code.Folder != filepath.Dir(beside.Path) || read.Version != beside.Version {
		t.Errorf("read_item = %+v, want the code beside the report", read)
	}
	if text := toText(t, backlog); strings.Contains(text, "probe") {
		t.Errorf("read_backlog answered %s, want nothing of the code", text)
	}
}

func toText(t *testing.T, value any) string {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
