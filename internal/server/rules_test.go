package server_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestTheRulesReachTheAssistantAsToolErrorsWithTheirMessage(t *testing.T) {
	criteria := map[string]any{"acceptance_criteria": []any{"It works."}}
	for name, rule := range map[string]struct {
		projects []string
		tool     string
		args     map[string]any
		want     string
	}{
		"no project": {
			tool: "create_iteration", args: map[string]any{"label": "1", "title": "First"},
			want: "create one",
		},
		"more than one open project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "create_iteration", args: map[string]any{"label": "1", "title": "First"},
			want: `"feature-a", "feature-b"`,
		},
		"a project label that does not exist": {
			projects: []string{"feature-a"},
			tool:     "create_iteration", args: map[string]any{"project": "feature-z", "label": "1", "title": "First"},
			want: `project "feature-z" does not exist`,
		},
		"a repeated iteration label": {
			projects: []string{"feature-a"},
			tool:     "create_iteration", args: map[string]any{"label": "1", "title": "Again"},
			want: `iteration "1" already exists`,
		},
		"a repeated story label in the same iteration": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "label": "1", "title": "Again", "document": criteria},
			want: `story "1" already exists in iteration "1"`,
		},
		"a story without acceptance criteria": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "label": "2", "title": "Vague", "document": map[string]any{"points": 3}},
			want: `"acceptance_criteria"`,
		},
		"a story with points as text": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "label": "2", "title": "Spike", "document": map[string]any{
				"acceptance_criteria": []any{"It works."}, "points": "Spike 2h",
			}},
			want: "a time box belongs to a spike",
		},
		"a story with points out of the scale": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "label": "2", "title": "Four", "document": map[string]any{
				"acceptance_criteria": []any{"It works."}, "points": 4,
			}},
			want: "1, 2, 3, 5, 8, 13 or 21",
		},
		"a story for an iteration that does not exist": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "9", "label": "1", "title": "Lost", "document": criteria},
			want: `iteration "9" does not exist`,
		},
		"read_backlog with no project": {
			tool: "read_backlog", args: map[string]any{},
			want: "create one",
		},
		"read_backlog with more than one open project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "read_backlog", args: map[string]any{},
			want: `"feature-a", "feature-b"`,
		},
		"read_backlog of a project that does not exist": {
			projects: []string{"feature-a"},
			tool:     "read_backlog", args: map[string]any{"project": "feature-z"},
			want: `project "feature-z" does not exist`,
		},
		"read_item with no project": {
			tool: "read_item", args: map[string]any{"label": "1"},
			want: "create one",
		},
		"read_item with more than one open project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "read_item", args: map[string]any{"label": "1"},
			want: `"feature-a", "feature-b"`,
		},
		"read_item of a project that does not exist": {
			projects: []string{"feature-a"},
			tool:     "read_item", args: map[string]any{"project": "feature-z", "label": "1"},
			want: `project "feature-z" does not exist`,
		},
		"read_item of an item that does not exist": {
			projects: []string{"feature-a"},
			tool:     "read_item", args: map[string]any{"label": "7"},
			want: `story or spike "7" does not exist in project "feature-a"`,
		},
		"change_item_status with no project": {
			tool: "change_item_status", args: map[string]any{"version": "v0", "label": "1", "status": "done"},
			want: "create one",
		},
		"change_item_status with more than one open project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "label": "1", "status": "done"},
			want: `"feature-a", "feature-b"`,
		},
		"change_item_status of a project that does not exist": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "project": "feature-z", "label": "1", "status": "done"},
			want: `project "feature-z" does not exist`,
		},
		"change_item_status of an item that does not exist": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "label": "7", "status": "done"},
			want: `story or spike "7" does not exist in project "feature-a"`,
		},
		"change_item_status to an unknown status": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "label": "1", "status": "closed"},
			want: `"pending", "in_progress", "done", "discarded"`,
		},
		"change_item_status with a reason for a status other than discarded": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "label": "1", "status": "done", "reason": "Shipped"},
			want: `the argument "reason" applies only to a discard`,
		},
		"change_item_status to discarded without a reason": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "label": "1", "status": "discarded"},
			want: `"reason"`,
		},
		"a spike without uncertainties": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "label": "S1", "title": "Vague", "document": map[string]any{"time_box": "2h"}},
			want: `"uncertainties"`,
		},
		"a spike without a time box": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "label": "S1", "title": "Endless", "document": map[string]any{"uncertainties": []any{"Does it work?"}}},
			want: `"time_box"`,
		},
		"a spike carrying its discovery": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "label": "S1", "title": "Known", "document": spikeDocument("discovery", "It works.")},
			want: `the spike field "discovery" is written by the server`,
		},
		"a story carrying the status it had before a deletion": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "label": "2", "title": "Hidden", "document": map[string]any{
				"acceptance_criteria": []any{"It works."}, "status_before_deletion": "pending",
			}},
			want: `the story field "status_before_deletion" is written by the server`,
		},
		"a spike carrying the date of a deletion": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "label": "S1", "title": "Hidden", "document": spikeDocument("deleted_at", "2026-01-01")},
			want: `the spike field "deleted_at" is written by the server`,
		},
		"a spike with the label of a story": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "label": "1", "title": "Again", "document": spikeDocument()},
			want: `story "1" already exists in iteration "1"`,
		},
		"a spike for an iteration that does not exist": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "9", "label": "S1", "title": "Lost", "document": spikeDocument()},
			want: `iteration "9" does not exist`,
		},
		"change_item_status without a version": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"label": "1", "status": "done"},
			want: `missing properties: ["version"]`,
		},
		"change_item_status with a discovery for a story": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "label": "1", "status": "done", "discovery": "It works."},
			want: `the argument "discovery" applies only to concluding a spike`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			for _, project := range rule.projects {
				callTool(t, session, "create_project", map[string]any{"label": project}, &struct{}{})
			}
			if len(rule.projects) == 1 {
				startIterationWithAStory(t, session)
			}

			message := callToolError(t, session, rule.tool, rule.args)

			if !strings.Contains(message, rule.want) {
				t.Errorf("%s error = %q, want one containing %q", rule.tool, message, rule.want)
			}
		})
	}
}

func startIterationWithAStory(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Only",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}},
	}, &struct{}{})
}

func versionOf(t *testing.T, session *mcp.ClientSession, label string) string {
	t.Helper()
	var read item
	callTool(t, session, "read_item", map[string]any{"label": label}, &read)
	return read.Version
}

func spikeDocument(extra ...string) map[string]any {
	document := map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "2h"}
	for i := 0; i+1 < len(extra); i += 2 {
		document[extra[i]] = extra[i+1]
	}
	return document
}
