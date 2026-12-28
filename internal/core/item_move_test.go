package core_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func moveItem(t *testing.T, workspace core.Workspace, move core.ItemMove) core.Item {
	t.Helper()
	move.Version = readItem(t, workspace, move.Number).Version
	moved, err := workspace.MoveItem(move)
	if err != nil {
		t.Fatal(err)
	}
	return moved.Item
}

func asRead(t *testing.T, workspace core.Workspace, numbers ...string) (asked []core.ItemAsRead) {
	t.Helper()
	for _, number := range numbers {
		asked = append(asked, core.ItemAsRead{Number: number, Version: readItem(t, workspace, number).Version})
	}
	return asked
}

func moveMany(t *testing.T, workspace core.Workspace, iteration string, numbers ...string) (core.Moved, error) {
	t.Helper()
	asked := asRead(t, workspace, numbers...)
	return workspace.MoveItem(core.ItemMove{Number: asked[0].Number, Version: asked[0].Version, Others: asked[1:], Iteration: iteration})
}

func TestManyItemsMoveTogetherInOneCommit(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	createSpike(t, workspace, "1", "b")
	createStory(t, workspace, "2", "c")
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "done"})
	putInBacklog(t, workspace, core.NewItem{Title: "d", AcceptanceCriteria: "- a", DependsOn: []string{"1"}})

	moved, err := moveMany(t, workspace, "2", "4", "1", "3", "2", "1")

	number := func(i core.Item) int { return i.Number }
	if err != nil || moved.Number != 4 || numbersOf(moved.Others, number) != "1, 3, 2" || !slices.Equal(moved.AlreadyThere, []int{3}) {
		t.Fatalf("MoveItem() = %+v, %v, want 4, 1, 3 and 2, and that 3 was there", moved, err)
	}
	for _, item := range append(moved.Others, moved.Item) {
		if item.Iteration != 2 || len(item.Problems) > 0 || item.Warning != "" || item.Version != readItem(t, workspace, fmt.Sprint(item.Number)).Version {
			t.Errorf("moved = %+v, want it in iteration 2 as it is read, with nothing to warn of", item)
		}
	}
	checkProposals(t, workspace)
	if message := gittest.Git(t, repository(), "log", "-1", "--format=%B"); !strings.HasPrefix(message, "sample it02: 3 items moved together\n\nS004 moved from backlog\nS001 moved from it01\nK002 moved from it01\n\n") {
		t.Errorf("the message = %q", message)
	}

	if _, err := moveMany(t, workspace, "backlog", "1", "4"); err != nil {
		t.Fatal(err)
	}
	if _, err := moveMany(t, workspace, "backlog", "1", "2"); err != nil {
		t.Fatal(err)
	}
	if log := lastCommits(t, "3"); log != "sample backlog: K002 moved from it02\nsample backlog: 2 items moved together\nsample it02: 3 items moved together\n" {
		t.Errorf("log = %q", log)
	}
}

func TestWhenOneOfManyCannotMoveNoneDoesAndEachIsNamed(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Free")
	createStory(t, workspace, "1", "Started")
	putInBacklog(t, workspace, core.NewItem{Title: "Not ready"})
	createStory(t, workspace, "1", "Broken")
	createStory(t, workspace, "2", "There")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	replaceByHand(t, "sample/it01/S004.md", "status: pending", "status: urgent")
	asked := asRead(t, workspace, "1", "2", "3", "5")
	asked = append(asked, core.ItemAsRead{Number: "4"}, core.ItemAsRead{Number: "9"})
	before := files(t)
	move := func(iteration string, asked ...core.ItemAsRead) error {
		return errorOf(workspace.MoveItem(core.ItemMove{Number: asked[0].Number, Version: asked[0].Version, Others: asked[1:], Iteration: iteration}))
	}

	err := move("2", asked...)
	checkRefused(t, "MoveItem()", err, "nothing was moved:\nstory 2 is in progress ", "\nstory 3 cannot go to iteration 2 without acceptance_criteria", pathOf("sample/it01/S004.md"), "\nstory, spike or bug 9 does not exist")
	for _, one := range []string{"story 1 ", "story 5 "} {
		if err != nil && strings.Contains(err.Error(), one) {
			t.Errorf("MoveItem() error = %q, want nothing of %s", err, one)
		}
	}
	checkRefused(t, "MoveItem()", move("2", asked[0], core.ItemAsRead{Number: "5", Version: "old"}, core.ItemAsRead{Number: "3", Version: "old"}), "nothing was moved:\nstory 3 changed since version old was read")
	if err := move("8", asked[0], asked[2]); err == nil || strings.Count(err.Error(), "iteration 8 does not exist") != 1 {
		t.Errorf("MoveItem() error = %v, want what is wrong with the iteration once", err)
	}
	checkRefused(t, "MoveItem()", move("", asked[0], asked[2]), `moving a story needs the argument "iteration"`)
	checkRefused(t, "MoveItem()", move("1", asked[0], asked[1]), "nothing was moved:\nstory 1 is already in iteration 1\nstory 2 is already in iteration 1")
	checkSameFiles(t, before)
}

func TestAMoveOfManyKilledHalfWayLeavesEachItemWholeAndIsFinishedByTheSameMove(t *testing.T) {
	checkout := newCheckout(t)
	workspace := openWorkspace(t, checkout)
	if _, err := workspace.CreateProject(core.NewProject{Label: "sample"}); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"First", "Second"} {
		createIteration(t, workspace, title)
	}
	for range 3 {
		createStory(t, workspace, "1", "a")
	}
	t.Run("killed", func(t *testing.T) {
		gittest.BeforeGit(t, "ls-files --stage", func(call *standin.Call) standin.Then {
			if call.Args[len(call.Args)-1] != "sample/it01/S002.md" {
				return standin.GoOn
			}
			return standin.KillTheCaller(call)
		})
		process := exec.Command(os.Args[0], "-test.run=^TestProcessOfARole$")
		process.Dir, process.Env = checkout, append(os.Environ(), processRole+"=move many", processStart+"=0")
		if err := process.Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})
	if left := files(t); left["acme/repo/sample/it02/S001.md"] == "" || left["acme/repo/sample/it01/S002.md"] == "" {
		t.Fatalf("the files = %v, want the first item moved and the second not", slices.Sorted(maps.Keys(left)))
	}
	if backlog := readBacklog(t, workspace); len(backlog.Problems) > 0 {
		t.Errorf("problems = %q, want none", backlog.Problems)
	}

	moved, err := moveMany(t, workspace, "2", "1", "2", "3")

	if err != nil || !slices.Equal(moved.AlreadyThere, []int{1}) {
		t.Errorf("MoveItem() = %+v, %v, want the rest moved", moved, err)
	}
	checkOrder(t, workspace, "", "1, 2, 3")
	if status := gittest.Git(t, repository(), "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want all committed", status)
	}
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
