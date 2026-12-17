package server_test

import (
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
		bug.Priority != "high" || len(bug.Needs) != 1 || bug.Theme != "Server" || bug.Origin != "Another project" || !strings.HasSuffix(bug.Path, "/it01/B002.md") {
		t.Errorf("create_bug returned %+v, want the bug 2 with what was given", bug)
	}
	if !strings.Contains(refused, `missing the field "evidence": what was seen`) {
		t.Errorf("create_bug with no evidence error = %q, want what is missing", refused)
	}
}
