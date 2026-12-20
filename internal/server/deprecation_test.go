package server_test

import (
	"context"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/deprecation"
	"github.com/br-arruda/xp-mcp-server/internal/server"
)

func TestAToolThatGoesAwayStillAnswersAndSaysWhatTakesItsPlaceInEachAnswerAndRefusalAndInItsDescription(t *testing.T) {
	server.ToolsGoingAway["read_item"] = deprecation.GoingAway{What: "read_item", InPlaceOf: "read_text", RemovedIn: "0.10.0"}
	t.Cleanup(func() { delete(server.ToolsGoingAway, "read_item") })
	session := newSession(t)
	want := "read_item goes away in xp 0.10.0; use read_text in its place"
	var read, other struct {
		Number  int      `json:"number"`
		Notices []string `json:"deprecation_notices"`
	}

	callTool(t, session, "read_item", map[string]any{"number": 1}, &read)
	callTool(t, session, "read_backlog", map[string]any{}, &other)
	refusal := callToolError(t, session, "read_item", map[string]any{"number": 99})
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if read.Number != 1 || len(read.Notices) != 1 || read.Notices[0] != want {
		t.Errorf("read_item answered %+v, want item 1 with the notice %q", read, want)
	}
	if len(other.Notices) > 0 {
		t.Errorf("read_backlog answered the notices %q, want none", other.Notices)
	}
	if !strings.Contains(refusal, want) {
		t.Errorf("the refusal is %q, want %q in it", refusal, want)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "read_item" && !strings.HasPrefix(tool.Description, want+". ") {
			t.Errorf("the description of read_item is %q, want it to start with %q", tool.Description, want)
		}
	}
}
