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

	bug := createBug(t, workspace, core.NewItem{Iteration: "1", Priority: "high", DependsOn: []string{"1"}, Theme: "Server", Origin: "Another project"})

	want := core.Item{
		Project: "sample", Type: "bug", Number: 2, Iteration: 1, Title: "It does not connect", Status: "pending", Priority: "high", DependsOn: []int{1}, Needs: []int{1},
		Theme: "Server", Origin: "Another project", Evidence: seen, CreatedAt: bug.CreatedAt, UpdatedAt: bug.CreatedAt, Version: bug.Version, Path: pathOf("sample/it01/B002.md"),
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

func TestANewFileOfAFolderWithTheLetterOfABugIsABugAndNeedsItsEvidence(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "1")
	saved["B9.md"] = "---\ntitle: It stops\n---\n\n## Evidence\n\nIt stops.\n"

	checkDone(t, changeFolder(t, workspace, read, saved), "bug 9 of 1 created B9.md")

	read, saved = readFolder(t, workspace, "1")
	saved["B10.md"] = "---\ntitle: It stops\n---\n"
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
