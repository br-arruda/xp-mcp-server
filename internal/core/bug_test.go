package core_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const seen = "- `xp mcp` says:\n\n  ```text\n  ## connection refused\n  ```\n- On a second machine.\n- It should connect."

func createBug(t *testing.T, workspace core.Workspace, bug core.NewItem) core.Item {
	t.Helper()
	bug.Title, bug.Evidence = "It does not connect", seen
	created, err := workspace.CreateBug(bug)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestABugIsAnItemWithTheNextNumberItsEvidenceAndTheFieldsOfAStoryButThePoints(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")

	bug := createBug(t, workspace, core.NewItem{Iteration: "1", Priority: "high", DependsOn: []string{"1"}, Origin: "Another project"})

	want := core.Item{
		Project: "sample", Type: "bug", Number: 2, Iteration: 1, Title: "It does not connect", Status: "pending", Priority: "high", DependsOn: []int{1}, Needs: []int{1},
		Origin: "Another project", Evidence: seen, CreatedAt: bug.CreatedAt, UpdatedAt: bug.CreatedAt, Version: bug.Version, Path: pathOf("sample/bugs/B002.md"),
	}
	if got := fieldsOf(bug); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(fieldsOf(readItem(t, workspace, "B002")), want) {
		t.Errorf("CreateBug() = %+v, want %+v", got, want)
	}
	if next := createStory(t, workspace, "1", "After"); next.Number != 3 {
		t.Errorf("the story after the bug has the number %d, want 3", next.Number)
	}
	checkRefused(t, "ReadItem()", errorOf(workspace.ReadItem(core.ItemName{Number: "S002"})), "2 is a bug, not a story")
	_, points := changeFields(workspace, t, "2", map[string]any{"points": 3})
	checkRefused(t, "ChangeItem()", points, `the field "points" of a bug is not changed here`)
}

func TestABugWithNoEvidenceIsRefusedSayingWhatIsMissing(t *testing.T) {
	workspace := newProject(t)
	before := files(t)
	for _, evidence := range []string{"", " \n\t"} {
		_, err := workspace.CreateBug(core.NewItem{Iteration: "1", Title: "It stops", Evidence: evidence})

		checkRefused(t, "CreateBug()", err, `the bug is missing the field "evidence"`, "what was seen", "the message, the log or the command", "with the secrets taken out",
			"where", "what was expected")
	}
	checkSameFiles(t, before)
}

func TestTheEvidenceOfABugIsCorrectedAndNeverTakenAway(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1"})

	changed, err := changeFields(workspace, t, "1", map[string]any{"evidence": "It also says it here."})
	_, taken := changeFields(workspace, t, "1", map[string]any{"evidence": ""})

	if err != nil || changed.Evidence != "It also says it here." {
		t.Errorf("ChangeItem() = %+v, %v, want the new evidence", changed, err)
	}
	checkRefused(t, "ChangeItem()", taken, `the section "## Evidence" is empty`)
}

func TestTheCriteriaOfABugFollowTheRulesOfTheOnesOfAStoryAndItNeedsNone(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1", AcceptanceCriteria: "- It connects.\n- (client) It connects there."})
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	_, validated := workspace.CreateBug(core.NewItem{Iteration: "1", Title: "a", Evidence: "a", AcceptanceCriteria: "- [x] (client) Yes."})
	checkRefused(t, "CreateBug()", validated, "only the person can validate the acceptance criterion 1")

	left, err := workspace.ReadCriteriaLeft(core.CriteriaFilter{})
	if err != nil || len(left.Items) != 1 || left.Items[0].Type != "bug" || len(left.Items[0].NotMet) != 2 {
		t.Errorf("ReadCriteriaLeft() = %+v, %v, want the two of bug 1", left, err)
	}
	if one, err := workspace.ReadCriteriaLeft(core.CriteriaFilter{Item: "B001"}); err != nil || len(one.Items) != 1 {
		t.Errorf("ReadCriteriaLeft() of bug 1 = %+v, %v, want it", one, err)
	}
	if waiting := readBacklog(t, workspace).WaitingValidations; waiting != 1 {
		t.Errorf("waiting validations = %d, want the one of the bug", waiting)
	}
	mark := func(number string, marks core.Marks) (core.Item, error) {
		return workspace.ChangeItem(core.ItemChange{Number: number, Version: readItem(t, workspace, number).Version, Marks: marks})
	}
	marked, err := mark("1", core.Marks{Met: []int{1}})
	if err != nil || !strings.Contains(marked.AcceptanceCriteria, "- [x] It connects.") {
		t.Errorf("ChangeItem() = %+v, %v, want the first met", marked, err)
	}
	_, none := mark("2", core.Marks{Met: []int{1}})
	checkRefused(t, "ChangeItem()", none, "bug 2 has no acceptance criteria to mark")
	if without, err := changeFields(workspace, t, "1", map[string]any{"acceptance_criteria": ""}); err != nil || without.AcceptanceCriteria != "" {
		t.Errorf("ChangeItem() = %+v, %v, want the bug with no criteria", without, err)
	}
}

func TestANewFileInTheFolderOfTheBugsIsABugAndNeedsItsEvidence(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "1")
	saved["bugs/B9.md"] = "---\n---\n# It stops\n\n## Evidence\n\nIt stops.\n"

	checkDone(t, changeFolder(t, workspace, read, saved), "bug 9 of 1 created bugs/B9.md")

	read, saved = readFolder(t, workspace, "1")
	saved["bugs/new.md"] = "---\n---\n# It stops\n"
	_, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))
	checkRefused(t, "ChangeFolder()", err, `the section "## Evidence" is missing`)
}

func TestTheNamesOfEvidenceAndOfTheRootCauseAreSettingsOfTheProject(t *testing.T) {
	workspace := newProject(t)
	rename := func(section, heading string) error {
		settings, err := workspace.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		return errorOf(workspace.ChangeSettings(core.SettingsChange{Section: section, Heading: heading, Version: settings.Version}))
	}
	if err := rename("evidence", "Evidência"); err != nil {
		t.Fatal(err)
	}
	if err := rename("root_cause", "Causa raiz"); err != nil {
		t.Fatal(err)
	}

	createBug(t, workspace, core.NewItem{Iteration: "1"})

	if text := readText(t, workspace, core.ItemName{Number: "1"}).Text; !strings.HasPrefix(text, "\n## Evidência\n\n") {
		t.Errorf("text = %q, want the heading of the project", text)
	}
	checkRefused(t, "ChangeSettings()", rename("evidence", "Evidence"), `the section evidence is already "## Evidência" in the records 1`)
	_, english := conclude(workspace, t, core.StatusChange{Number: "1", Findings: found, Decisions: "none", Result: "It connects."})
	checkRefused(t, "done", english, `under a heading "### Causa raiz"`)
	if _, err := changeFields(workspace, t, "1", map[string]any{"findings": "### Causa raiz\n\nA porta."}); err != nil {
		t.Fatal(err)
	}
	checkRefused(t, "ChangeSettings()", rename("root_cause", "Root cause"), `the section root_cause is already "### Causa raiz" in the records 1`)
	if !slices.Contains(core.ReservedLabels(), "bugs") || !slices.Contains(core.ReservedLabels(), "root_cause") {
		t.Errorf("reserved labels = %v, want the words of a bug", core.ReservedLabels())
	}
}

func TestAnOpenBugComesFirstInItsIterationAndIsTheNextOfTheProject(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "high", "", " 1")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	next := func(want int) {
		t.Helper()
		if got := readBacklog(t, workspace).Next; got != want {
			t.Errorf("next = %d, want %d", got, want)
		}
	}
	next(2)

	createBug(t, workspace, core.NewItem{Iteration: "2", Priority: "low"})
	next(4)
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	createBug(t, workspace, core.NewItem{Iteration: "1", Priority: "high"})
	createBug(t, workspace, core.NewItem{Iteration: "1", Priority: "high", DependsOn: []string{"1"}})

	checkOrder(t, workspace, "6, 5, 7[1], 2, 1, 3[1]", "4")
	next(6)
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "in_progress"})
	next(4)
	t.Setenv("XP_HOST", "desk")
	next(6)
	changeStatus(t, workspace, core.StatusChange{Number: "6", Status: "discarded", Reason: "Not one"})
	changeStatus(t, workspace, core.StatusChange{Number: "5", Status: "discarded", Reason: "Not one"})
	next(1)
	checkOrder(t, workspace, "7[1], 2, 1, 3[1]", "4")
	whole, err := workspace.ReadIteration("", "1", "")
	if err != nil || whole.Items[0].Number != 7 || whole.Items[len(whole.Items)-1].Number != 5 {
		t.Errorf("items = %+v, %v, want the open bug first and the discarded ones last", whole.Items, err)
	}
}

const found = "Not the network: another program connects.\n\n### Root cause\n\nThe port was wrong."

func TestABugIsDoneOnlyWithItsRootCauseAndItsResult(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	before := files(t)
	for findings, says := range map[string]string{
		"":                                `concluding a bug needs the argument "findings": the path followed, with what was ruled out and how, and then, under a heading "### Root cause", `,
		"The port was wrong.":             `needs the root cause in its findings, under a heading "### Root cause"`,
		"### Root cause":                  "### Root cause",
		"### Root cause\n\n### Next":      "### Root cause",
		"```\n### Root cause\nno\n```":    "### Root cause",
		"#### Root cause\n\nThe port.":    "### Root cause",
		"Under the root cause: the port.": "not proven",
	} {
		_, err := conclude(workspace, t, core.StatusChange{Number: "1", Findings: findings, Decisions: "none", Result: "It connects."})

		checkRefused(t, "done with the findings "+findings, err, says)
	}
	_, noResult := conclude(workspace, t, core.StatusChange{Number: "1", Findings: found, Decisions: "none"})
	checkRefused(t, "done", noResult, `concluding a bug needs the argument "result"`)
	checkSameFiles(t, before)

	done, err := conclude(workspace, t, core.StatusChange{Number: "1", Findings: found, Decisions: "none",
		Result: "The port of the configuration was corrected. The cause is outside the project, so there is no commit."})

	if err != nil || done.Status != "done" || done.Findings != found {
		t.Errorf("done = %+v, %v, want it with its findings and no commit", done, err)
	}
}

func TestTheFindingsOfABugAreWrittenOnTheWayAndCountAtDone(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	write := func(findings string) core.Item {
		t.Helper()
		changed, err := changeFields(workspace, t, "1", map[string]any{"findings": findings})
		if err != nil || changed.Findings != findings {
			t.Fatalf("ChangeItem() = %+v, %v, want the findings %q", changed, err, findings)
		}
		return changed
	}
	write("Not the network.")
	write("")
	write("Not the network.")
	_, noCause := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It connects."})
	checkRefused(t, "done", noCause, "needs the root cause", "change_item or xp edit")
	_, over := conclude(workspace, t, core.StatusChange{Number: "1", Findings: found, Decisions: "none", Result: "It connects."})
	checkRefused(t, "done", over, `the argument "findings" would replace what bug 1 already has`)
	write(found)

	done, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It connects."})

	if err != nil || done.Findings != found {
		t.Errorf("done = %+v, %v, want the findings that it had", done, err)
	}
}

func TestABugIsDoneOnlyWithTheCriteriaThatItHasMet(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1", AcceptanceCriteria: "- It connects."})

	_, err := conclude(workspace, t, core.StatusChange{Number: "1", Findings: found, Decisions: "none", Result: "It connects."})

	checkRefused(t, "done", err, "bug 1 cannot be done while these acceptance criteria are not met", "1. It connects.")
}

func TestABugThatWasNotOneIsDiscardedWithItsReasonAndKeepsItsFindings(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	if _, err := changeFields(workspace, t, "1", map[string]any{"findings": "Nobody can make it happen again."}); err != nil {
		t.Fatal(err)
	}
	discard := func(reason, findings string) error {
		return errorOf(workspace.ChangeItemStatus(core.StatusChange{
			Number: "1", Version: readItem(t, workspace, "1").Version, Status: "discarded", Reason: reason, Findings: findings}))
	}
	checkRefused(t, "discarded", discard("", ""), `discarding a bug needs the argument "reason"`)
	checkRefused(t, "discarded", discard("Not one", "Other"), `the argument "findings" applies only to the change to done; change the item to write it before`)

	if err := discard("It does not happen again", ""); err != nil {
		t.Fatal(err)
	}
	if kept := readItem(t, workspace, "1"); kept.Status != "discarded" || kept.Findings != "Nobody can make it happen again." {
		t.Errorf("discarded = %+v, want it with its findings", kept)
	}
}

func TestWhatABugInterruptsIsToldWhenItStartsAndToBeResumedWhenItIsClosed(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Ours")
	createSpike(t, workspace, "2", "Ours too")
	createStory(t, workspace, "1", "Of the desk")
	createStory(t, workspace, "1", "Pending")
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	start := func(number string) core.Item {
		t.Helper()
		return changeStatus(t, workspace, core.StatusChange{Number: number, Status: "in_progress"})
	}
	if alone := start("5"); alone.ToResume != "" {
		t.Errorf("the start of the only item in progress says %q, want nothing", alone.ToResume)
	}
	changeStatus(t, workspace, core.StatusChange{Number: "5", Status: "pending"})
	for _, number := range []string{"1", "2"} {
		if story := start(number); story.ToResume != "" {
			t.Errorf("the start of %s says %q, want nothing, because it is no bug", number, story.ToResume)
		}
	}
	t.Setenv("XP_HOST", "desk")
	start("3")
	t.Setenv("XP_HOST", "laptop")
	before := files(t)["acme/repo/sample/stories/S001.md"]

	started := start("5")
	done, err := conclude(workspace, t, core.StatusChange{Number: "5", Findings: found, Decisions: "none", Result: "It connects."})
	start("6")
	discarded := changeStatus(t, workspace, core.StatusChange{Number: "6", Status: "discarded", Reason: "Not one"})

	const ours = `story 1, "Ours"; spike 2, "Ours too"`
	if want := "Interrupted, and to be resumed when bug 5 is closed: " + ours; started.ToResume != want {
		t.Errorf("the start says %q, want %q", started.ToResume, want)
	}
	if want := "To be resumed, now that bug 5 is closed: " + ours; err != nil || done.ToResume != want {
		t.Errorf("done says %q, %v, want %q", done.ToResume, err, want)
	}
	if want := "To be resumed, now that bug 6 is closed: " + ours; discarded.ToResume != want {
		t.Errorf("discarded says %q, want %q", discarded.ToResume, want)
	}
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	if never := changeStatus(t, workspace, core.StatusChange{Number: "7", Status: "discarded", Reason: "Not one"}); never.ToResume != "" {
		t.Errorf("discarding a bug that never started says %q, want nothing", never.ToResume)
	}
	if read := readItem(t, workspace, "5"); read.ToResume != "" || read.Version != done.Version || files(t)["acme/repo/sample/stories/S001.md"] != before {
		t.Errorf("read = %+v, want nothing of it in the records, nor in the version", read)
	}
}

func TestWhatAnInsaneItemInterruptsIsToldAsForABug(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Ours")
	createStories(t, workspace, "2", "insane")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})

	started := changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	discarded := changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "discarded", Reason: "Not now"})

	if want := `Interrupted, and to be resumed when story 2 is closed: story 1, "Ours"`; started.ToResume != want {
		t.Errorf("the start says %q, want %q", started.ToResume, want)
	}
	if want := `To be resumed, now that story 2 is closed: story 1, "Ours"`; discarded.ToResume != want {
		t.Errorf("the end says %q, want %q", discarded.ToResume, want)
	}
}

func TestALowBugIsNotProposedToLeaveItsIterationBecauseItComesFirst(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1", Priority: "low"})
	createStories(t, workspace, "1", "low")

	checkProposals(t, workspace, "2 is low, and nothing open depends on it; it may leave iteration 1")
}

func TestOneRootCauseWithSomethingBelowItIsEnoughWhenTheHeadingIsRepeated(t *testing.T) {
	workspace := newProject(t)
	createBug(t, workspace, core.NewItem{Iteration: "1"})

	done, err := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "It connects.",
		Findings: "### Root cause\n\n### Root cause\n\nThe port was wrong."})

	if err != nil || done.Status != "done" {
		t.Errorf("done = %+v, %v, want the bug done", done, err)
	}
}
