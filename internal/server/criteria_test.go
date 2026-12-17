package server_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnAssistantMarksTheCriteriaOneByOneAndAsksForTheOnesOfThePersonBeforeDone(t *testing.T) {
	session := newSession(t)
	var story, marked, validated, done core.Item
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "a", "acceptance_criteria": "- One.\n- Two.\n- (client) Three."}, &story)

	callTool(t, session, "change_item", map[string]any{"number": 2, "version": story.Version, "met": []int{1, 2}}, &marked)
	notAsked := callToolError(t, session, "change_item", map[string]any{"number": 2, "version": marked.Version, "met": []int{3}})
	tooEarly := callToolError(t, session, "change_item_status", map[string]any{"number": 2, "version": marked.Version, "status": "done", "decisions": "none", "result": "It is kept."})
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": marked.Version, "met": []int{3}, "validated_on": "2026-12-17", "not_met": []int{2}}, &validated)

	if marked.AcceptanceCriteria != "- [x] One.\n- [x] Two.\n- [ ] (client) Three." || validated.AcceptanceCriteria != "- [x] One.\n- [ ] Two.\n- [x] (client, 2026-12-17) Three." {
		t.Errorf("change_item returned %q and then %q, want the criteria with their marks", marked.AcceptanceCriteria, validated.AcceptanceCriteria)
	}
	if !strings.Contains(notAsked, `give the argument "validated_on"`) || !strings.Contains(tooEarly, "not met:\n  3. (client) Three.\n") {
		t.Errorf("the refusals are %q and %q, want what to ask the person", notAsked, tooEarly)
	}
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": validated.Version, "met": []int{2}}, &marked)
	callTool(t, session, "change_item_status", map[string]any{"number": 2, "version": marked.Version, "status": "done", "decisions": "none", "result": "It is kept."}, &done)
	if done.Status != "done" {
		t.Errorf("change_item_status returned %+v, want it done", done)
	}
}
