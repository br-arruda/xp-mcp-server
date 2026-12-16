package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheAnswerToAStartThatAnotherHostAlreadyMadeSaysSoInAFieldOfItsOwn(t *testing.T) {
	session, remote, folder, on := hosts(t)
	on("laptop")
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	var story core.Item
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "one", "acceptance_criteria": "- It works."}, &story)
	on("desk")
	changeStatus(t, session, 1, map[string]any{"status": "in_progress", "by": "ana"})
	on("laptop")
	gittest.ArrivesAtTheNextCommit(t, remote, 1)

	var answer struct {
		core.Item
		Started []core.AlreadyStarted `json:"already_started"`
	}
	callTool(t, session, "change_item_status", map[string]any{"number": 1, "version": story.Version, "status": "in_progress"}, &answer)

	if len(answer.Started) != 1 || answer.Started[0].On != "desk" || answer.Started[0].By != "ana" || answer.StartedOn != "desk" ||
		!strings.Contains(answer.Started[0].Notice, "was already started on desk") || !strings.Contains(answer.Started[0].Notice, "it is not yours") {
		t.Errorf("change_item_status returned %+v, want who already has the story", answer)
	}

	on("desk")
	if err := os.Remove(filepath.Join(folder, "desk", ".local/share/xp/.git/xp-exchange")); err != nil {
		t.Fatal(err)
	}
	answer.Started = nil
	if callTool(t, session, "read_item", map[string]any{"number": 1}, &answer); len(answer.Started) != 0 || answer.StartedOn != "desk" {
		t.Errorf("read_item on the host that has the story = %+v, want nothing told", answer)
	}
}

func TestARefusalAlsoSaysWhichStartWasLost(t *testing.T) {
	session, remote, _, on := hosts(t)
	on("laptop")
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "one", "acceptance_criteria": "- It works."}, &struct{}{})
	on("desk")
	callTool(t, session, "read_backlog", map[string]any{}, &struct{}{})
	if err := os.Rename(remote, remote+".away"); err != nil {
		t.Fatal(err)
	}
	changeStatus(t, session, 1, map[string]any{"status": "in_progress"})
	if err := os.Rename(remote+".away", remote); err != nil {
		t.Fatal(err)
	}
	on("laptop")
	changeStatus(t, session, 1, map[string]any{"status": "in_progress"})
	on("desk")

	if refused := callToolError(t, session, "read_item", map[string]any{"number": 9}); !strings.Contains(refused, "\nstory 1 (project feature-a) was already started on laptop, at ") {
		t.Errorf("a refusal = %q, want also the start that was lost", refused)
	}
}

func TestTheToolSeesWhoHasTheItemNowHoweverRecentTheLastFetchIs(t *testing.T) {
	session, _, _, on := hosts(t)
	on("laptop")
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "one", "acceptance_criteria": "- It works."}, &struct{}{})
	on("desk")
	story := readItem(t, session, 1)
	on("laptop")
	changeStatus(t, session, 1, map[string]any{"status": "in_progress"})
	on("desk")

	refused := callToolError(t, session, "change_item_status", map[string]any{"number": 1, "version": story.Version, "status": "in_progress"})

	if !strings.Contains(refused, "story 1 is already in progress on laptop") || strings.Contains(refused, "was already started") {
		t.Errorf("a start = %q, want it refused", refused)
	}
}
