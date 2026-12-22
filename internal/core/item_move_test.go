package core_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func moveItem(t *testing.T, workspace core.Workspace, move core.ItemMove) core.Item {
	t.Helper()
	move.Version = readItem(t, workspace, move.Number).Version
	item, err := workspace.MoveItem(move)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestAPendingItemGoesToAnotherIterationWithItsFileOrItsFolder(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	createSpike(t, workspace, "1", "b")
	createStory(t, workspace, "2", "c")
	writeByHand(t, "sample/it01/K002/main.go", "package main")

	story := moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "it02"})
	spike := moveItem(t, workspace, core.ItemMove{Number: "2", Iteration: "2"})

	checkOrder(t, workspace, "", "1, 2, 3")
	if log := lastCommits(t, "3"); log != "sample it02: K002 moved from it01\nsample it02: S001 moved from it01\nsample it01: K002 changed by hand\n" {
		t.Errorf("log = %q", log)
	}
	if story.UpdatedAt == story.CreatedAt || story.Iteration != 2 || story.Path != pathOf("sample/it02/S001.md") || spike.Iteration != 2 || spike.Path != pathOf("sample/it02/K002/README.md") {
		t.Errorf("moved = %+v and %+v, want both in iteration 2", story, spike)
	}
	if entries, err := os.ReadDir(pathOf("sample/it01")); err != nil || len(entries) != 1 || files(t)["acme/repo/sample/it02/K002/main.go"] != "package main" {
		t.Errorf("iteration 1 holds %v (%v), want its file alone and the code with the spike", entries, err)
	}
	if status := gittest.Git(t, repository(), "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want all committed", status)
	}
}

func TestAMoveThatBreaksARuleIsRefusedAndChangesNothing(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Started")
	createStory(t, workspace, "1", "Pending")
	createStory(t, workspace, "2", "Elsewhere")
	createIteration(t, workspace, "Closed")
	closeIteration(t, workspace, core.IterationClosing{Number: "3"})
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"})
	before := files(t)
	for says, move := range map[string]core.ItemMove{
		"only a pending story changes iteration":               {Number: "1", Iteration: "2"},
		"story 2 is already in iteration 1":                    {Number: "2", Iteration: "1"},
		`moving a story needs the argument "iteration"`:        {Number: "2"},
		"a story, spike or bug goes only to an open iteration": {Number: "2", Iteration: "3"},
		"iteration 9 does not exist":                           {Number: "2", Iteration: "9"},
		`"S001" is not the number of an iteration`:             {Number: "2", Iteration: "S001"},
	} {
		move.Version = readItem(t, workspace, move.Number).Version
		checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(move)), says)
	}
	checkSameFiles(t, before)
}

func TestAMoveDoesNotTakeThePlaceOfAnotherFile(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "a")
	writeByHand(t, "sample/it02/K001/notes.txt", "mine")
	version := readItem(t, workspace, "1").Version

	_, err := workspace.MoveItem(core.ItemMove{Number: "1", Version: version, Iteration: "2"})

	if err == nil || files(t)["acme/repo/sample/it02/K001/notes.txt"] != "mine" {
		t.Errorf("MoveItem() error = %v, want it refused and the file kept", err)
	}
	if _, err := os.Stat(pathOf("sample/it01/K001/README.md")); errors.Is(err, fs.ErrNotExist) {
		t.Error("the spike left its iteration")
	}
}

func TestAScriptOfASpikeIsStillExecutableAfterTheSpikeMoved(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		workspace := newProject(t)
		asOnTheSystem(t)
		createSpike(t, workspace, "1", "a")
		writeByHand(t, "sample/it01/K001/run.sh", "echo run\n")
		makeExecutable(t, "sample/it01/K001/run.sh")

		moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "2"})

		checkExecutable(t, "sample/it02/K001/run.sh", true)
	})
}

// asOnTheSystem has git of the records take the modes as it does on the system that xp serves: Windows keeps no
// executable bit in the folder, and git there knows it.
func asOnTheSystem(t *testing.T) {
	t.Helper()
	if system.Windows() {
		gittest.Git(t, repository(), "config", "core.fileMode", "false")
	}
}

// makeExecutable does it as a person does on Windows too, where only git keeps it: with a commit of their own.
func makeExecutable(t *testing.T, path string) {
	t.Helper()
	if !system.Windows() {
		if err := os.Chmod(pathOf(path), 0o700); err != nil {
			t.Fatal(err)
		}
		return
	}
	gittest.Git(t, repository(), "add", "--chmod=+x", "acme/repo/"+path)
	gittest.Git(t, repository(), "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "executable by hand")
}

// checkExecutable looks at what git has of the file, and where the folder keeps it, at the file.
func checkExecutable(t *testing.T, path string, want bool) {
	t.Helper()
	info, err := os.Stat(pathOf(path))
	if err != nil {
		t.Fatal(err)
	}
	inGit := gittest.Git(t, repository(), "ls-tree", "--format=%(objectmode)", "HEAD", "acme/repo/"+path)
	if !system.Windows() && (info.Mode()&0o100 != 0) != want || (inGit == "100755\n") != want {
		t.Errorf("%s is %v, and %s in git, want it executable: %v", path, info.Mode(), inGit, want)
	}
}
