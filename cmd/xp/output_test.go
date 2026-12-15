package main_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"go.yaml.in/yaml/v4"
)

func TestShowAndBacklogWithOutputJSONOrYAMLPrintWhatTheToolsAnswer(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Story one",
		"document": map[string]any{"acceptance_criteria": []any{"It works.", "Line one\nline two"}, "points": 2},
	})
	item := decode(t, callTool(t, session, "read_item", map[string]any{"label": "1"}))
	backlog := decode(t, callTool(t, session, "read_backlog", map[string]any{}))

	for _, run := range []struct {
		args []string
		want map[string]any
	}{
		{[]string{"show", "--output", "json", "1"}, item},
		{[]string{"show", "--output", "yaml", "1"}, item},
		{[]string{"backlog", "--output", "json"}, backlog},
		{[]string{"backlog", "--output", "yaml"}, backlog},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if printed := decodeOutput(t, run.args[2], stdout); !reflect.DeepEqual(printed, run.want) || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %v, nothing and 0",
				run.args, stdout, stderr, status, run.want)
		}
	}
	if text, _, _ := runXP(t, checkout, "show", "--output", "text", "1"); !strings.HasPrefix(text, "Story 1: Story one\n") {
		t.Errorf("xp show --output text printed %q, want what xp show prints", text)
	}
	_, stderr, status := runXP(t, checkout, "show", "--output", "json", "9")
	if want := `xp show: story or spike "9" does not exist in project "feature-a"` + "\n"; stderr != want || status != 1 {
		t.Errorf("xp show --output json of a missing item: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func decodeOutput(t *testing.T, format, printed string) map[string]any {
	t.Helper()
	if format == "json" {
		return decode(t, printed)
	}
	var loaded any
	if err := yaml.Load([]byte(printed), &loaded); err != nil {
		t.Fatalf("loading the YAML %q: %v", printed, err)
	}
	asJSON, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	return decode(t, string(asJSON))
}
