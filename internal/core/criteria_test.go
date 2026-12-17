package core_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func createStoryWith(t *testing.T, workspace core.Workspace, criteria string) core.Item {
	t.Helper()
	story, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Story", AcceptanceCriteria: criteria})
	if err != nil {
		t.Fatal(err)
	}
	return story
}

func TestDoneIsRefusedNamingEachCriterionNotMetAndHowToGoOn(t *testing.T) {
	workspace := newProject(t)
	long := strings.Repeat("very ", 40) + "long."
	createStoryWith(t, workspace, "- [x] One.\n- Two "+long+"\n  - [x] Nested.\n- (client) Three.")
	before := files(t)

	_, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It works."})

	checkRefused(t, "done", err, "story 1 cannot be done while these acceptance criteria are not met:\n  2. Two very", "very...\n  3. (client) Three.\n",
		"change_item or xp edit", "ask them", "in the decisions")
	if strings.Contains(err.Error(), "One.") || strings.Contains(err.Error(), long) {
		t.Errorf("done error = %q, want only the first words of the ones not met", err)
	}
	checkSameFiles(t, before)

	replaceByHand(t, "sample/it01/S001.md", "[ ] (client) Three", "[x] (client) Three")
	replaceByHand(t, "sample/it01/S001.md", "[ ] Two", "[x] Two")
	if done, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It works."}); err != nil || done.Status != "done" {
		t.Errorf("done = %+v, %v, want what the person ticked by hand to be enough", done, err)
	}
}

func TestACriterionWithNoBoxCountsAsNotMetAndOnlyAWriteOfTheCriteriaGivesItOne(t *testing.T) {
	workspace := newProject(t)
	writeByHand(t, "sample/it01/S001.md", "---\ntitle: Old\nstatus: pending\n---\n\n## Acceptance criteria\n\n- One.\n- Two.\n")

	if read := readItem(t, workspace, "1"); read.AcceptanceCriteria != "- One.\n- Two." || len(read.Problems) != 0 {
		t.Errorf("ReadItem() = %+v, want it as the person wrote it", read)
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	if _, err := changeFields(workspace, t, "1", map[string]any{"title": "Other"}); err != nil {
		t.Fatal(err)
	}
	if content := files(t)[storyFile]; !strings.Contains(content, "\n- One.\n- Two.\n") {
		t.Errorf("after other changes the file is\n%s\nwant the criteria as they were", content)
	}
	_, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It works."})
	checkRefused(t, "done", err, "\n  1. One.\n  2. Two.\n")
	if edited, err := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": "- One.\n- [x] Two."}); err != nil || edited.AcceptanceCriteria != "- [ ] One.\n- [x] Two." {
		t.Errorf("ChangeItem() = %+v, %v, want a box in each", edited, err)
	}
}

func TestNothingOfTheCriteriaOfAClosedItemIsJudgedOrChanged(t *testing.T) {
	workspace := newProject(t)
	const done = "---\ntitle: Old\nstatus: done\nclosed_at: 2026-12-01\n---\n\n## Acceptance criteria\n\n- One.\n"
	writeByHand(t, "sample/it01/S001.md", done)

	text := readText(t, workspace, core.ItemName{Number: "1"})
	if _, err := workspace.ChangeText(core.TextChange{Number: "1", Version: text.Version, Text: text.Text + "\n## Notes\n\nMore.\n"}); err != nil {
		t.Fatal(err)
	}
	_, err := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": "- [x] One."})

	checkRefused(t, "a change", err, "never changes again")
	if content := files(t)[storyFile]; content != done+"\n## Notes\n\nMore.\n" || len(readItem(t, workspace, "1").Problems) != 0 {
		t.Errorf("the file is\n%s\nwant only the notes more", content)
	}
}

func TestWhatThePersonWritesInAnEditorGetsItsBoxesAndKeepsTheirTicks(t *testing.T) {
	workspace := newProject(t)
	createStoryWith(t, workspace, "- One.\n- (client) Two.")
	const typed, want = "- [x] One.\n- [x] (client) Two.\n- Three.", "- [x] One.\n- [x] (client) Two.\n- [ ] Three."
	file, err := workspace.ReadItemFile(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	item, err := workspace.ChangeItemFile(core.FileChange{Number: "1", Read: file.Content, Content: strings.Replace(file.Content, "- [ ] One.\n- [ ] (client) Two.", typed, 1)})
	if err != nil || item.AcceptanceCriteria != want {
		t.Errorf("ChangeItemFile() = %+v, %v, want %q", item, err, want)
	}

	text := readText(t, workspace, core.ItemName{Number: "1"})
	given := strings.Replace(text.Text, want, typed, 1) + "\n## Notes\n\n- Not a criterion.\n"
	written, err := workspace.ChangeText(core.TextChange{Number: "1", Version: text.Version, Text: given})
	if err != nil || written.Text != "\n## Acceptance criteria\n\n"+want+"\n\n## Notes\n\n- Not a criterion.\n" {
		t.Errorf("ChangeText() = %+v, %v, want a box in each criterion alone", written, err)
	}
}
