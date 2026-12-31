package core_test

import (
	"strings"
	"testing"
	"time"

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

func mark(workspace core.Workspace, t *testing.T, number string, marks core.Marks) (core.Item, error) {
	t.Helper()
	return workspace.ChangeItem(core.ItemChange{Number: number, Version: readItem(t, workspace, number).Version, Marks: marks})
}

func TestCriteriaAreMarkedByTheirPlacesAndTheHistorySaysWhich(t *testing.T) {
	workspace := newProject(t)
	createStoryWith(t, workspace, "- One.\n- [x] Two.\n- Three.")

	marked, err := mark(workspace, t, "1", core.Marks{Met: []int{1, 3}, NotMet: []int{2}})

	if err != nil || marked.AcceptanceCriteria != "- [x] One.\n- [ ] Two.\n- [x] Three." || marked.Version != readItem(t, workspace, "1").Version {
		t.Errorf("ChangeItem() = %+v, %v, want the criteria with their marks", marked, err)
	}
	if log := lastCommits(t, "1"); log != "sample it01: S001 acceptance criteria 1, 3 met, 2 not met\n" {
		t.Errorf("the commit says %q", log)
	}
	again, err := workspace.ChangeItem(core.ItemChange{Number: "1", Version: marked.Version, Fields: map[string]any{"title": "Other"}, Marks: core.Marks{Met: []int{2}}})
	if err != nil || again.Title != "Other" || again.AcceptanceCriteria != "- [x] One.\n- [x] Two.\n- [x] Three." {
		t.Errorf("ChangeItem() with a title too = %+v, %v, want both", again, err)
	}
}

func TestAMarkThatCannotBeGivenIsRefusedAndChangesNothing(t *testing.T) {
	workspace := newProject(t)
	read := createStoryWith(t, workspace, "- One.\n- (client) Two.")
	createSpike(t, workspace, "1", "Spike")
	before := files(t)
	for _, refused := range []struct {
		number string
		marks  core.Marks
		says   string
	}{
		{"1", core.Marks{Met: []int{3}}, "no acceptance criterion 3; they go from 1 to 2"},
		{"1", core.Marks{NotMet: []int{0}}, "no acceptance criterion 0"},
		{"1", core.Marks{Met: []int{1}, NotMet: []int{1}}, "both as met and as not met"},
		{"1", core.Marks{Met: []int{1, 2}}, "2. (client) Two.\nAsk them, and only with their yes give the argument \"validated_on\""},
		{"1", core.Marks{Met: []int{2}, ValidatedOn: "yesterday"}, `"validated_on" is "yesterday", a day after today or none`},
		{"1", core.Marks{Met: []int{1}, ValidatedOn: "2026-12-17"}, `"validated_on" applies only to`},
		{"2", core.Marks{Met: []int{1}}, "spike 2 has no acceptance criteria to mark"},
	} {
		_, err := mark(workspace, t, refused.number, refused.marks)
		checkRefused(t, "a mark", err, refused.says)
	}
	_, both := workspace.ChangeItem(core.ItemChange{Number: "1", Version: read.Version, Fields: map[string]any{"acceptance_criteria": "- Two."}, Marks: core.Marks{Met: []int{1}}})
	_, stale := workspace.ChangeItem(core.ItemChange{Number: "1", Version: "old", Marks: core.Marks{Met: []int{9}}})
	checkRefused(t, "the text with a mark", both, "not both")
	checkRefused(t, "a mark in what is another by now", stale, "changed since version old was read")
	checkSameFiles(t, before)
}

func TestWhatOnlyTheClientValidatesKeepsTheDayWhileItIsMet(t *testing.T) {
	workspace := newProject(t)
	createStoryWith(t, workspace, "- One.\n- (client) Two.")

	met, err := mark(workspace, t, "1", core.Marks{Met: []int{1, 2}, ValidatedOn: "2026-12-17"})
	if err != nil || met.AcceptanceCriteria != "- [x] One.\n- [x] (client, 2026-12-17) Two." {
		t.Errorf("ChangeItem() = %+v, %v, want the day beside the client", met, err)
	}
	notMet, err := mark(workspace, t, "1", core.Marks{NotMet: []int{2}})
	if err != nil || notMet.AcceptanceCriteria != "- [x] One.\n- [ ] (client) Two." {
		t.Errorf("ChangeItem() = %+v, %v, want no day", notMet, err)
	}
}

func TestNoTextOfAnAssistantTicksWhatTheClientValidatesWithoutTheDay(t *testing.T) {
	workspace := newProject(t)
	createStoryWith(t, workspace, "- One.\n- (client) Two.")
	const ticked = "- [ ] One.\n- [x] (client) Two."
	text := readText(t, workspace, core.ItemName{Number: "1"})
	change := core.TextChange{Number: "1", Version: text.Version, Text: strings.Replace(text.Text, "[ ] (client)", "[x] (client)", 1)}
	before := files(t)

	_, created := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Other", AcceptanceCriteria: ticked})
	_, changed := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": ticked})
	_, withoutTheMark := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": "- [x] Two."})
	_, written := workspace.ChangeText(change)
	for name, err := range map[string]error{"CreateStory()": created, "ChangeItem()": changed, "ChangeItem() with no (client)": withoutTheMark, "ChangeText()": written} {
		checkRefused(t, name, err, "only the person can validate the acceptance criterion", `"Two."`, "- [x] (client, 2026-12-17)")
	}
	checkSameFiles(t, before)

	change.ByHand = true
	if _, err := workspace.ChangeText(change); err != nil || readItem(t, workspace, "1").AcceptanceCriteria != ticked {
		t.Errorf("ChangeText() by hand = %v, want the tick of the person", err)
	}
	if kept, err := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": ticked + "\n- Three."}); err != nil || kept.AcceptanceCriteria != ticked+"\n- [ ] Three." {
		t.Errorf("ChangeItem() = %+v, %v, want what the person had ticked kept", kept, err)
	}
	if said, err := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": "- [x] (client, 2026-12-17) Other."}); err != nil || said.AcceptanceCriteria != "- [x] (client, 2026-12-17) Other." {
		t.Errorf("ChangeItem() = %+v, %v, want the day to be enough", said, err)
	}
}

func TestNoTickOfWhatTheClientValidatesGoesWithoutARealDay(t *testing.T) {
	workspace := newProject(t)
	createStoryWith(t, workspace, "- One.\n- (client) The mail arrives.")
	text := readText(t, workspace, core.ItemName{Number: "1"})
	before := files(t)
	for _, ticked := range []string{
		"- [x] (client, 2099-01-01) The mail arrives.", "- [x] The mail arrives.", "- [x] A mail arrives", "- [x] (client) The mail arrives.",
	} {
		criteria := "- [ ] One.\n" + ticked
		_, changed := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": criteria})
		_, written := workspace.ChangeText(core.TextChange{Number: "1", Version: text.Version, Text: strings.Replace(text.Text, "- [ ] One.\n- [ ] (client) The mail arrives.", criteria, 1)})
		for name, err := range map[string]error{"ChangeItem()": changed, "ChangeText()": written} {
			checkRefused(t, name+" with "+ticked, err, "only the person can validate the acceptance criterion 2")
		}
		if strings.Contains(ticked, "(client") {
			_, created := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Other", AcceptanceCriteria: "- (client) Before.\n" + ticked})
			checkRefused(t, "CreateStory() with "+ticked, created, "only the person can validate the acceptance criterion 2")
		}
	}
	_, noList := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": "[ ] One.\n[x] (client) The mail arrives."})
	checkRefused(t, "ChangeItem() with no list", noList, "only the person can validate the acceptance criterion 2")
	_, future := mark(workspace, t, "1", core.Marks{Met: []int{2}, ValidatedOn: "2099-01-01"})
	checkRefused(t, "a mark on a day to come", future, `"validated_on" is "2099-01-01", a day after today`)
	checkSameFiles(t, before)

	today := time.Now().Format(time.DateOnly)
	if said, err := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": "- [x] One.\n- [x] (client, " + today + ") The mail arrives."}); err != nil || !strings.Contains(said.AcceptanceCriteria, today) {
		t.Errorf("ChangeItem() with the day of today = %+v, %v, want it accepted", said, err)
	}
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

	replaceByHand(t, "sample/stories/S001.md", "[ ] (client) Three", "[x] (client) Three")
	if _, err := mark(workspace, t, "1", core.Marks{Met: []int{2}}); err != nil {
		t.Fatal(err)
	}
	if done, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It works."}); err != nil || done.Status != "done" {
		t.Errorf("done = %+v, %v, want what the person ticked by hand to be enough", done, err)
	}
}

func TestDoneIsRefusedOfAStoryWithNoCriterion(t *testing.T) {
	workspace := newProject(t)
	writeByHand(t, "sample/stories/S001.md", "---\nstatus: pending\niteration: 1\n---\n# Empty\n\n## Acceptance criteria\n\n- [x]\n- [ ]\n")
	before := files(t)

	_, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It works."})

	checkRefused(t, "done", err, "story 1 cannot be done with no acceptance criterion; write them")
	checkSameFiles(t, before)
}

func TestACriterionWithNoBoxCountsAsNotMetAndOnlyAWriteOfTheCriteriaGivesItOne(t *testing.T) {
	workspace := newProject(t)
	writeByHand(t, "sample/stories/S001.md", "---\nstatus: pending\niteration: 1\n---\n# Old\n\n## Acceptance criteria\n\n- One.\n- Two.\n")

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

	if marked, err := mark(workspace, t, "1", core.Marks{Met: []int{2}}); err != nil || marked.AcceptanceCriteria != "- [ ] One.\n- [x] Two." {
		t.Errorf("ChangeItem() = %+v, %v, want a box in each", marked, err)
	}
}

func TestNothingOfTheCriteriaOfAClosedItemIsJudgedOrChanged(t *testing.T) {
	workspace := newProject(t)
	const done = "---\nstatus: done\niteration: 1\nclosed_at: 2026-12-01\n---\n# Old\n\n## Acceptance criteria\n\n- One.\n"
	writeByHand(t, "sample/stories/S001.md", done)

	text := readText(t, workspace, core.ItemName{Number: "1"})
	if _, err := workspace.ChangeText(core.TextChange{Number: "1", Version: text.Version, Text: text.Text + "\n## Notes\n\nMore.\n"}); err != nil {
		t.Fatal(err)
	}
	_, err := mark(workspace, t, "1", core.Marks{Met: []int{1}})

	checkRefused(t, "a mark", err, "never changes again")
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
