package server_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheRulesReachTheAssistantAsToolErrorsWithTheirMessage(t *testing.T) {
	for name, rule := range map[string]struct {
		projects []string
		tool     string
		args     map[string]any
		want     string
	}{
		"no project": {
			tool: "create_iteration", args: map[string]any{"title": "First"},
			want: "create one",
		},
		"more than one project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "create_iteration", args: map[string]any{"title": "First"},
			want: `"feature-a", "feature-b"`,
		},
		"a project label that does not exist": {
			projects: []string{"feature-a"},
			tool:     "create_iteration", args: map[string]any{"project": "feature-z", "title": "First"},
			want: `project "feature-z" does not exist`,
		},

		"a story without acceptance criteria": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "title": "Vague", "points": 3},
			want: `"acceptance_criteria"`,
		},
		"a story with points as text": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "title": "Spike", "acceptance_criteria": "- [x] It works.", "points": "Spike 2h"},
			want: `/properties/points`,
		},
		"a story with points out of the scale": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "1", "title": "Four", "acceptance_criteria": "- [x] It works.", "points": 4},
			want: "1, 2, 3, 5, 8, 13 or 21",
		},
		"a story for an iteration that does not exist": {
			projects: []string{"feature-a"},
			tool:     "create_story", args: map[string]any{"iteration": "9", "title": "Lost", "acceptance_criteria": "- [x] It works."},
			want: `iteration 9 does not exist`,
		},
		"read_backlog with no project": {
			tool: "read_backlog", args: map[string]any{},
			want: "create one",
		},
		"read_backlog with more than one project and no label": {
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
			tool: "read_item", args: map[string]any{"number": "1"},
			want: "create one",
		},
		"read_item with more than one project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "read_item", args: map[string]any{"number": "1"},
			want: `"feature-a", "feature-b"`,
		},
		"read_item of a project that does not exist": {
			projects: []string{"feature-a"},
			tool:     "read_item", args: map[string]any{"project": "feature-z", "number": "1"},
			want: `project "feature-z" does not exist`,
		},
		"read_item of an item that does not exist": {
			projects: []string{"feature-a"},
			tool:     "read_item", args: map[string]any{"number": "7"},
			want: `story, spike or bug 7 does not exist in project "feature-a"`,
		},
		"change_item_status with no project": {
			tool: "change_item_status", args: map[string]any{"version": "v0", "number": "1", "status": "done"},
			want: "create one",
		},
		"change_item_status with more than one project and no label": {
			projects: []string{"feature-a", "feature-b"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "number": "1", "status": "done"},
			want: `"feature-a", "feature-b"`,
		},
		"change_item_status of a project that does not exist": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "project": "feature-z", "number": "1", "status": "done"},
			want: `project "feature-z" does not exist`,
		},
		"change_item_status of an item that does not exist": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "number": "7", "status": "done"},
			want: `story, spike or bug 7 does not exist in project "feature-a"`,
		},
		"change_item_status to an unknown status": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "number": "1", "status": "closed"},
			want: `"pending", "in_progress", "done", "discarded"`,
		},
		"change_item_status with a reason for a status other than discarded": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "number": "1", "status": "done", "reason": "Shipped"},
			want: `the argument "reason" applies only to a discard`,
		},
		"change_item_status to discarded without a reason": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "number": "1", "status": "discarded"},
			want: `"reason"`,
		},
		"a spike without uncertainties": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "title": "Vague", "time_box": "2h"},
			want: `"uncertainties"`,
		},
		"a spike without a time box": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "1", "title": "Endless", "uncertainties": "Does it work?"},
			want: `"time_box"`,
		},

		"a spike for an iteration that does not exist": {
			projects: []string{"feature-a"},
			tool:     "create_spike", args: map[string]any{"iteration": "9", "title": "Lost", "uncertainties": "Does it work?", "time_box": "2h"},
			want: `iteration 9 does not exist`,
		},
		"change_item_status without a version": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"number": "1", "status": "done"},
			want: `missing properties: ["version"]`,
		},
		"change_item_status with a findings for a story": {
			projects: []string{"feature-a"},
			tool:     "change_item_status", args: map[string]any{"version": "v0", "number": "1", "status": "done", "findings": "It works."},
			want: `the argument "findings" applies only to concluding a spike or a bug`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			session := connect(t, gittest.NewCheckout(t, origin))
			for _, project := range rule.projects {
				callTool(t, session, "create_project", map[string]any{"label": project}, &struct{}{})
			}
			clearDefaults(t)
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
