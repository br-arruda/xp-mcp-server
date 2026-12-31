package core_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const storyFile = "acme/repo/sample/stories/S001.md"

func readFile(t *testing.T, workspace core.Workspace, number string) core.ItemFile {
	t.Helper()
	file, err := workspace.ReadItemFile(core.ItemName{Number: number})
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func saveFile(workspace core.Workspace, read core.ItemFile, content string) (core.Item, error) {
	return workspace.ChangeItemFile(core.FileChange{Number: "1", Read: read.Content, Content: content})
}

// edited puts each text of the pairs in the place of the one before it.
func edited(t *testing.T, content string, pairs ...string) string {
	t.Helper()
	for n := 0; n < len(pairs); n += 2 {
		if strings.Count(content, pairs[n]) != 1 {
			t.Fatalf("%q is not once in\n%s", pairs[n], content)
		}
		content = strings.Replace(content, pairs[n], pairs[n+1], 1)
	}
	return content
}

func TestTheFileOfAnItemIsWrittenWholeInOneCommitByteForByte(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	read := readFile(t, workspace, "1")
	if read.Content != files(t)[storyFile] || read.Item.Number != 1 {
		t.Fatalf("ReadItemFile() = %+v, want the file as it is", read)
	}
	// So that the date of the change is another.
	replaceByHand(t, "sample/stories/S001.md", "updated_at: "+read.Item.UpdatedAt, "updated_at: 2026-01-31 # mine")
	read = readFile(t, workspace, "1")
	content := edited(t, read.Content, "status: pending\n", "# why\nstatus: 'pending'   # so\n\n", "# Story\n", "\n#  Edited  \n", "It works.", "It is edited.") + "\r\n## Notes\n\tç"
	commits := strings.Count(lastCommits(t, "100"), "\n")

	item, err := saveFile(workspace, read, content)

	if err != nil || item.Title != "Edited" || item.AcceptanceCriteria != "- [x] It is edited." || item.UpdatedAt == "2026-01-31" {
		t.Errorf("ChangeItemFile() = %+v, %v, want what was saved with the date of now", item, err)
	}
	if want := strings.Replace(content, "2026-01-31", item.UpdatedAt, 1); files(t)[storyFile] != want {
		t.Errorf("the file is\n%q\nwant\n%q", files(t)[storyFile], want)
	}
	if log := lastCommits(t, "1"); log != "sample it01: S001 title, text changed\n" {
		t.Errorf("log = %q", log)
	}
	// What was changed by hand has a commit of its own.
	if now := strings.Count(lastCommits(t, "100"), "\n"); now != commits+2 {
		t.Errorf("%d commits, want %d", now, commits+2)
	}

	read = readFile(t, workspace, "1")
	prose := read.Content + "\nMore.\n"
	if _, err := saveFile(workspace, read, prose); err != nil || files(t)[storyFile] != prose {
		t.Errorf("ChangeItemFile() of the prose alone: %v, want the date as it was in\n%s", err, files(t)[storyFile])
	}
}

func TestWhatIsWrongInTheFileOfAnItemIsToldWithItsLineAndNothingIsWritten(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	read := readFile(t, workspace, "1")
	before := files(t)
	for _, wrong := range []struct{ old, replacement, says string }{
		{"status: pending\n", "status: pending\npriority: urgent\npoints: 4\n", "line 3: the field \"priority\" is \"urgent\"; write insane, high, normal, low or lowest\n" +
			"line 4: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21"},
		{"status: pending\n", "status: pending\norigin: [\n", "is not valid YAML"},
		{"# Story\n", "#\n", "line 7: the story has no title"},
		{"status: pending\n", "status: pending\ntime_box: 2h\n", `line 3: a story has no field "time_box"`},
		{"status: pending\n", "status: pending\ndepends_on: [1]\n", "cannot depend on itself"},
		{"## Acceptance criteria", "## Criteria", `the section "## Acceptance criteria" is missing`},
	} {
		_, err := saveFile(workspace, read, edited(t, read.Content, wrong.old, wrong.replacement))

		checkRefused(t, "ChangeItemFile()", err, wrong.says)
		if _, corrects := errors.AsType[core.NotAccepted](err); !corrects {
			t.Errorf("%v is not told as what the person can correct", err)
		}
	}
	checkSameFiles(t, before)
}

func TestWhatXPWritesIsNotChangedInTheFileAndTheRefusalSaysWhatDoesIt(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "ana"})
	read := readFile(t, workspace, "1")
	before := files(t)
	for _, wrong := range []struct{ old, replacement, says string }{
		{"status: in_progress", "status: donee", `line 2: the field "status" is written by xp alone; put back "in_progress"; "xp status 1 <status>" changes it`},
		{"status: in_progress\n", "", `the field "status" is written by xp alone; put back "in_progress"; "xp status 1 <status>" changes it`},
		{"status: in_progress\n", "status: in_progress\nclosed_at: 2026-01-31\n", `line 3: the field "closed_at" is written by xp alone; take it out; "xp status 1 done" changes it`},
		{"started_by: ana", "started_by: bia", `put back "ana"; "xp status --by <name> 1 in_progress" changes it`},
		{"started_by: ana\n", "started_by: ana\nbranch: feat/a\n", `the field "branch" is written by xp alone; take it out; "xp status --branch <name> 1 in_progress" changes it`},
		{"created_at: 2", "created_at: 1", `the field "created_at" is written by xp alone; put back "2`},
	} {
		_, err := saveFile(workspace, read, edited(t, read.Content, wrong.old, wrong.replacement))

		checkRefused(t, "ChangeItemFile()", err, wrong.says)
		if _, corrects := errors.AsType[core.NotAccepted](err); !corrects {
			t.Errorf("%v is not told as what the person can correct", err)
		}
	}
	checkSameFiles(t, before)
	if _, err := saveFile(workspace, read, edited(t, read.Content, "status: in_progress", "status: 'in_progress' # at last")); err != nil {
		t.Errorf("ChangeItemFile() with the same status in quotes: %v", err)
	}
}

func TestInTheFileOfAClosedItemOnlyTheProseChanges(t *testing.T) {
	for _, status := range []string{"done", "discarded"} {
		workspace := newProject(t)
		createStory(t, workspace, "1", "Story")
		change := core.StatusChange{Number: "1", Status: status}
		if status == "discarded" {
			change.Reason = "Obsolete"
		}
		changeStatus(t, workspace, change)
		read := readFile(t, workspace, "1")
		for _, wrong := range [][2]string{{"# Story", "# Edited"}, {"# Story", "# Story, so"}, {"It works.", "It is edited."}, {"status: " + status, "status: pending"}} {
			_, err := saveFile(workspace, read, edited(t, read.Content, wrong[0], wrong[1]))
			checkRefused(t, "ChangeItemFile()", err, "story 1 is "+status+" since ", "never changes again; its text may still change outside its sections")
		}

		notes := read.Content + "\n## Notes\n\nSlow.\n"
		if _, err := saveFile(workspace, read, notes); err != nil || files(t)[storyFile] != notes {
			t.Errorf("ChangeItemFile() of notes in a %s story: %v, want only them in\n%s", status, err, files(t)[storyFile])
		}
	}
}

func TestAFileChangedSinceItWasReadIsNotReplacedAndTheRefusalShowsIt(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	read := readFile(t, workspace, "1")
	writeByHand(t, "sample/stories/S001.md", read.Content+"By hand.\n")

	// What is wrong in it is of no use to correct any more.
	_, err := saveFile(workspace, read, edited(t, read.Content, "# Story", "#"))

	checkRefused(t, "ChangeItemFile()", err, "story 1 changed since it was read, and nothing was changed; this is "+pathOf("sample/stories/S001.md")+" now:\n"+read.Content+"By hand.")
	if _, corrects := errors.AsType[core.NotAccepted](err); corrects {
		t.Errorf("%v is told as what the person can correct", err)
	}
	if now := files(t)[storyFile]; now != read.Content+"By hand.\n" {
		t.Errorf("the file is\n%s\nwant what was written by hand", now)
	}
}

func TestAFileThatHasToBeCorrectedByHandIsNotOpened(t *testing.T) {
	for file, change := range map[string][2]string{
		"sample/stories/S001.md": {"status: pending", "status: pending\npoints: 4"}, "sample/project.md": {"\n---\n", "\nsections: none\n---\n"},
	} {
		workspace := newProject(t)
		createStory(t, workspace, "1", "Story")
		replaceByHand(t, file, change[0], change[1])

		_, err := workspace.ReadItemFile(core.ItemName{Number: "1"})

		checkRefused(t, "ReadItemFile()", err, "a record has to be corrected by hand first", pathOf(file))
	}
}
