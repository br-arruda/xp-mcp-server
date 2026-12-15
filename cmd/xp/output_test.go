package main_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"go.yaml.in/yaml/v4"
)

func TestShowBacklogAndTheListOfIterationsWithOutputJSONOrYAMLPrintWhatTheToolsAnswer(t *testing.T) {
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
	iteration := decode(t, callTool(t, session, "read_iteration", map[string]any{"label": "1"}))
	iterations := decode(t, callTool(t, session, "read_iterations", map[string]any{}))

	for _, run := range []struct {
		format string
		args   []string
		want   map[string]any
	}{
		{"json", []string{"show", "--output", "json", "1"}, item},
		{"yaml", []string{"show", "--output", "yaml", "1"}, item},
		{"json", []string{"backlog", "--output", "json"}, backlog},
		{"yaml", []string{"backlog", "--output", "yaml"}, backlog},
		{"json", []string{"show", "iteration", "--output", "json", "1"}, iteration},
		{"yaml", []string{"show", "iteration", "--output", "yaml", "1"}, iteration},
		{"json", []string{"list", "iterations", "--output", "json"}, iterations},
		{"yaml", []string{"list", "iterations", "--output", "yaml"}, iterations},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if printed := decodeOutput(t, run.format, stdout); !reflect.DeepEqual(printed, run.want) || stderr != "" || status != 0 {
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

func TestACommandThatWritesPrintsTheResultingRecordWithOutputJSONOrYAMLInsteadOfItsSentence(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	runXP(t, checkout, "create", "project", "feature-a")

	iteration, _, _ := runXP(t, checkout, "create", "iteration", "--output", "yaml", "1", "First")
	created, stderr, status := runXP(t, checkout, "create", "story", "--output", "json", "--iteration", "1",
		"--criterion", "It works.", "1", "Story one")
	shownCreated, _, _ := runXP(t, checkout, "show", "--output", "json", "1")
	started, _, _ := runXP(t, checkout, "status", "--output", "yaml", "1", "in_progress")
	shownStarted, _, _ := runXP(t, checkout, "show", "--output", "json", "1")

	if got := decodeOutput(t, "yaml", iteration); got["label"] != "1" || got["title"] != "First" || got["status"] != "open" {
		t.Errorf("xp create iteration --output yaml printed %q, want the iteration record", iteration)
	}
	if !reflect.DeepEqual(decode(t, created), decode(t, shownCreated)) || stderr != "" || status != 0 {
		t.Errorf("xp create story --output json printed %q, error output %q, exit status %d; want %q, nothing and 0",
			created, stderr, status, shownCreated)
	}
	if !reflect.DeepEqual(decodeOutput(t, "yaml", started), decode(t, shownStarted)) {
		t.Errorf("xp status --output yaml printed %q, want the story as xp show --output json prints it: %q", started, shownStarted)
	}
	if text, _, _ := runXP(t, checkout, "status", "--output", "text", "1", "pending"); text != `Story "1" of iteration "1" is now pending.`+"\n" {
		t.Errorf("xp status --output text printed %q, want the sentence", text)
	}
}

func TestEveryCommandThatPrintsARecordOffersTheOutputFlagInItsHelp(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	for _, command := range [][]string{
		{"create", "project"}, {"create", "iteration"}, {"create", "story"}, {"create", "spike"},
		{"edit"}, {"move"}, {"status"}, {"close", "iteration"}, {"delete"}, {"recover"},
		{"list", "projects"}, {"list", "iterations"}, {"list", "items"}, {"list", "stories"}, {"list", "spikes"},
		{"show"}, {"show", "iteration"},
	} {
		help, _, _ := runXP(t, checkout, append(command, "--help")...)

		if !strings.Contains(help, "  -output ") {
			t.Errorf("xp %v --help printed %q, want the flag -output described", command, help)
		}
	}
}
