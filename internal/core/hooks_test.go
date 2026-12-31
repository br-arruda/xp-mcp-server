package core_test

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func withHooks(t *testing.T, workspace core.Workspace) core.Workspace {
	t.Helper()
	gittest.AcceptHooks(t)
	with, err := workspace.Again()
	if err != nil {
		t.Fatal(err)
	}
	return with
}

func TestEveryWriteIsRefusedWithASecretAndNamesTheFileTheLineAndTheRule(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "One")
	createSpike(t, workspace, "1", "Probe")
	workspace = withHooks(t, workspace)
	before := files(t)
	story := readItem(t, workspace, "1")
	for call, refused := range map[string]error{
		"CreateStory":      errorOf(workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Two", Points: 1, AcceptanceCriteria: gittest.Secret})),
		"CreateIteration":  errorOf(workspace.CreateIteration(core.NewIteration{Title: gittest.Secret})),
		"ChangeItem":       errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: story.Version, Fields: map[string]any{"title": gittest.Secret}})),
		"ChangeText":       errorOf(workspace.ChangeText(core.TextChange{Number: "1", Text: "\n## Notes\n\n" + gittest.Secret + "\n", Append: true})),
		"ChangeItemStatus": errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: story.Version, Status: "discarded", Reason: gittest.Secret})),
	} {
		checkRefused(t, call, refused, "so nothing was written", pathOf("sample/"), "rule false-rule", "take it out")
		if refused != nil && strings.Contains(refused.Error(), gittest.Secret) {
			t.Errorf("%s error = %v, want no secret in it", call, refused)
		}
	}
	checkSameFiles(t, before)
}

func TestTheAnswerOfAWriteIsOfTheCorrectedFile(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "One")
	workspace = withHooks(t, workspace)

	added, err := workspace.ChangeText(core.TextChange{Number: "1", Text: "\n## Notes\n\nmore  \n", Append: true})
	if err != nil {
		t.Fatal(err)
	}

	read := readText(t, workspace, core.ItemName{Number: "1"})
	if added != read || !strings.HasSuffix(added.Text, "\nmore\n") {
		t.Errorf("ChangeText() = %+v, want the corrected text as it is read, %+v", added, read)
	}
	created, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Two", Points: 1, AcceptanceCriteria: "b  \nc"})
	if err != nil {
		t.Fatal(err)
	}
	if read := readItem(t, workspace, "2"); !reflect.DeepEqual(created, read) || strings.Contains(created.AcceptanceCriteria, "b  ") {
		t.Errorf("CreateStory() = %+v, want the corrected story as it is read, %+v", created, read)
	}
}

func TestWhatThePersonGaveWholeIsRefusedAtItsOwnLine(t *testing.T) {
	workspace := projectToEdit(t)
	workspace = withHooks(t, workspace)
	file, err := workspace.ReadItemFile(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	// Without the field that xp writes, the file that is written has a line more than the one that was given.
	given := file.Content + "\n" + gittest.Secret
	last := strings.Count(given, "\n") + 1

	refused, _ := errors.AsType[core.NotAccepted](errorOf(workspace.ChangeItemFile(core.FileChange{Number: "1", Read: file.Content, Content: given})))

	checkLine(t, "ChangeItemFile", refused, last)

	read, saved := readFolder(t, workspace, "1")
	saved["stories/S002.md"] += "\n" + gittest.Secret + "\n"
	saved["stories/mine.md"] = newStory + "\n" + gittest.Secret + "\n"
	saved["spikes/probe/README.md"] = strings.NewReplacer("Acceptance criteria", "Uncertainties", "---\n---", "---\ntime_box: 2h\n---").Replace(newStory)
	saved["spikes/probe/run.sh"] = "a\n" + gittest.Secret + "\n"
	before := files(t)
	_, err = workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))

	inFolder, _ := errors.AsType[core.NotAcceptedIn](err)
	if len(inFolder) != 3 {
		t.Fatalf("ChangeFolder() error = %v, want three files refused", err)
	}
	checkLine(t, "S002.md", inFolder["stories/S002.md"], strings.Count(saved["stories/S002.md"], "\n"))
	checkLine(t, "mine.md", inFolder["stories/mine.md"], strings.Count(saved["stories/mine.md"], "\n"))
	checkLine(t, "probe/run.sh", inFolder["spikes/probe/run.sh"], 2)
	checkSameFiles(t, before)
}

func checkLine(t *testing.T, call string, refused core.NotAccepted, line int) {
	t.Helper()
	if len(refused) != 1 || refused[0].Line != line || !strings.Contains(refused[0].Text, "false-rule") {
		t.Errorf("%s was refused with %+v, want the secret at line %d", call, []records.Problem(refused), line)
	}
}

func TestAReadingGoesOnWithASecretInAFileChangedByHand(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "One")
	workspace = withHooks(t, workspace)
	replaceByHand(t, "sample/stories/S001.md", "# One", "# "+gittest.Secret)

	if read := readItem(t, workspace, "1"); read.Title != gittest.Secret {
		t.Errorf("the title is %q, want it as it is in the file", read.Title)
	}
	checkRefused(t, "CreateIteration", errorOf(workspace.CreateIteration(core.NewIteration{Title: "Third"})), "changed by hand", pathOf("sample/stories/S001.md")+":7: ")
}

func TestWithoutItsConfigurationSetUpDownloadsNothingAndWhatWasAcceptedRunsAgainAfterIt(t *testing.T) {
	workspace := newProject(t)
	if _, err := workspace.SetUp(""); err != nil {
		t.Fatal(err)
	}
	workspace = withHooks(t, workspace)
	if err := os.Remove(repository() + "/.pre-commit-config.yaml"); err != nil {
		t.Fatal(err)
	}
	checkRefused(t, "CreateIteration", errorOf(workspace.CreateIteration(core.NewIteration{Title: "Third"})), "xp setup --only hooks")

	if _, err := workspace.SetUp(""); err != nil {
		t.Fatal(err)
	}

	createIteration(t, workspace, "Third")
}
