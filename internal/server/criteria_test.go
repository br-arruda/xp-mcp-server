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

func TestReadBacklogCountsTheValidationsOfThePersonAndListsTheCriteriaLeftWhenAsked(t *testing.T) {
	session := newSession(t)
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "a", "acceptance_criteria": "- [x] One.\n- (client) Two.\n- Three."}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "b", "acceptance_criteria": "- Four.", "depends_on": []int{2}}, &struct{}{})

	type backlog struct {
		core.Backlog
		Criteria []core.StoryWithCriteria `json:"criteria"`
	}
	var plain, ofClient, all backlog
	callTool(t, session, "read_backlog", map[string]any{}, &plain)
	callTool(t, session, "read_backlog", map[string]any{"criteria": "client"}, &ofClient)
	callTool(t, session, "read_backlog", map[string]any{"criteria": "all"}, &all)
	refused := callToolError(t, session, "read_backlog", map[string]any{"criteria": "some"})

	if plain.WaitingValidations != 1 || plain.Criteria != nil {
		t.Errorf("read_backlog = %+v, want one validation waiting and no criteria", plain)
	}
	if len(ofClient.Criteria) != 1 || ofClient.Criteria[0].Number != 2 || len(ofClient.Criteria[0].NotMet) != 1 || ofClient.Criteria[0].WaitingItems != 1 {
		t.Errorf("read_backlog with criteria client = %+v, want criterion 2 of story 2", ofClient.Criteria)
	}
	if len(all.Criteria) != 2 || all.Criteria[0].Number != 2 || len(all.Criteria[0].NotMet) != 2 {
		t.Errorf("read_backlog with criteria all = %+v, want stories 2 and 3", all.Criteria)
	}
	if !strings.Contains(refused, `"criteria" is "some"; give client or all`) {
		t.Errorf("read_backlog with criteria some was refused with %q", refused)
	}
}
