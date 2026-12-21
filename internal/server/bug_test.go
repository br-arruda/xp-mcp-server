package server_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestCreateBugAnswersThePendingBugAndWithNoEvidenceSaysWhatIsMissing(t *testing.T) {
	session := newSession(t)
	var bug core.Item
	callTool(t, session, "create_bug", map[string]any{
		"iteration": 1, "title": "It stops", "evidence": "It says no.", "acceptance_criteria": "- It goes on.", "priority": "high", "depends_on": []int{1}, "theme": "Server", "origin": "Another project",
	}, &bug)
	refused := callToolError(t, session, "create_bug", map[string]any{"iteration": 1, "title": "It stops"})

	if bug.Type != "bug" || bug.Number != 2 || bug.Status != "pending" || bug.Evidence != "It says no." || bug.AcceptanceCriteria != "- [ ] It goes on." ||
		bug.Priority != "high" || len(bug.Needs) != 1 || bug.Theme != "Server" || bug.Origin != "Another project" || !strings.HasSuffix(bug.Path, filepath.FromSlash("/it01/B002.md")) {
		t.Errorf("create_bug returned %+v, want the bug 2 with what was given", bug)
	}
	if !strings.Contains(refused, `missing the field "evidence": what was seen`) {
		t.Errorf("create_bug with no evidence error = %q, want what is missing", refused)
	}
}

func TestTheFindingsOfABugAreWrittenOnTheWayAndDoneAsksForTheRootCause(t *testing.T) {
	session := newSession(t)
	var bug, changed, done core.Item
	callTool(t, session, "create_bug", map[string]any{"iteration": 1, "title": "It stops", "evidence": "It says no."}, &bug)
	conclusion := map[string]any{"number": 2, "version": bug.Version, "status": "done", "decisions": "none", "result": "The cause is outside the project: no commit."}
	if refused := callToolError(t, session, "change_item_status", conclusion); !strings.Contains(refused, `concluding a bug needs the argument "findings"`) ||
		!strings.Contains(refused, `"### Root cause"`) {
		t.Errorf("change_item_status with no findings error = %q, want what they are", refused)
	}

	const found = "Not the network.\n\n### Root cause\n\nThe port was wrong."
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": bug.Version, "evidence": "It says no, twice.", "findings": found}, &changed)
	conclusion["version"] = changed.Version
	callTool(t, session, "change_item_status", conclusion, &done)

	if done.Status != "done" || done.Findings != found || done.Evidence != "It says no, twice." || done.Result == "" {
		t.Errorf("change_item_status returned %+v, want the bug done with what was found", done)
	}
}

func TestTheAnswerToTheStartOfABugNamesWhatItInterrupts(t *testing.T) {
	session := newSession(t)
	changeStatus(t, session, 1, map[string]any{"status": "in_progress"})
	callTool(t, session, "create_bug", map[string]any{"iteration": 1, "title": "It stops", "evidence": "It says no."}, &struct{}{})

	started := changeStatus(t, session, 2, map[string]any{"status": "in_progress"})

	if want := `Interrupted, and to be resumed when bug 2 is closed: story 1, "Only"`; started.ToResume != want {
		t.Errorf("change_item_status says %q, want %q", started.ToResume, want)
	}
}
