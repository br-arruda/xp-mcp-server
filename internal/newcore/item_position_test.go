package core_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	core "github.com/br-arruda/xp-mcp-server/internal/newcore"
)

func moveItem(t *testing.T, workspace core.Workspace, move core.ItemMove) core.Item {
	t.Helper()
	move.Version = readItem(t, workspace, move.Number).Version
	item, err := workspace.ChangeItemPosition(move)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func checkOrder(t *testing.T, workspace core.Workspace, want ...string) {
	t.Helper()
	var got []string
	for _, iteration := range readBacklog(t, workspace).Iterations {
		var numbers []string
		for _, item := range iteration.Items {
			numbers = append(numbers, fmt.Sprint(item.Number))
		}
		got = append(got, strings.Join(numbers, " "))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

func TestAnItemGoesBeforeAnotherOrToTheEndAndTheBacklogShowsTheNewOrder(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	createSpike(t, workspace, "1", "b")
	createStory(t, workspace, "1", "c")
	checkOrder(t, workspace, "1 2 3", "")

	moveItem(t, workspace, core.ItemMove{Number: "3", Before: "1"})
	checkOrder(t, workspace, "3 1 2", "")
	if log := lastCommits(t, "1"); log != "sample it01: S003 moved before S001\n" {
		t.Errorf("log = %q", log)
	}
	moveItem(t, workspace, core.ItemMove{Number: "3"})
	checkOrder(t, workspace, "1 2 3", "")
	moveItem(t, workspace, core.ItemMove{Number: "1", Before: "K002"})
	checkOrder(t, workspace, "1 2 3", "")
	moveItem(t, workspace, core.ItemMove{Number: "1", Before: "3"})
	checkOrder(t, workspace, "2 1 3", "")
}

func TestItemsWithoutAPositionKeepTheirPlaceWhenAnotherIsMovedAmongThem(t *testing.T) {
	workspace := newProject(t)
	for range 4 {
		createStory(t, workspace, "1", "a")
	}
	for number := range 4 {
		replaceByHand(t, fmt.Sprintf("sample/it01/S%03d.md", number+1), fmt.Sprintf("position: %d\n", number+1), "")
	}
	moveItem(t, workspace, core.ItemMove{Number: "4", Before: "2"})
	checkOrder(t, workspace, "1 4 2 3", "")
	moveItem(t, workspace, core.ItemMove{Number: "1"})
	checkOrder(t, workspace, "4 2 3 1", "")
}

func TestAPendingItemGoesToAnotherIterationWithItsFileOrItsFolder(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	createSpike(t, workspace, "1", "b")
	createStory(t, workspace, "2", "c")
	writeByHand(t, "sample/it01/K002/main.go", "package main")

	story := moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "it02", Before: "3"})
	spike := moveItem(t, workspace, core.ItemMove{Number: "2", Iteration: "2"})

	checkOrder(t, workspace, "", "1 3 2")
	if log := lastCommits(t, "3"); log != "sample it02: K002 moved from it01\nsample it02: S001 moved from it01\nsample it01: K002 changed by hand\n" {
		t.Errorf("log = %q", log)
	}
	if story.Iteration != 2 || story.Path != pathOf("sample/it02/S001.md") || spike.Iteration != 2 || spike.Path != pathOf("sample/it02/K002/README.md") {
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
		"only a pending story changes iteration":          {Number: "1", Iteration: "2"},
		"story 2 cannot go before itself":                 {Number: "2", Before: "2"},
		"story or spike 3 is not in iteration 1":          {Number: "2", Before: "3"},
		"story or spike 1 is not in iteration 2":          {Number: "2", Before: "1", Iteration: "2"},
		"a story or spike goes only to an open iteration": {Number: "2", Iteration: "3"},
		"iteration 9 does not exist":                      {Number: "2", Iteration: "9"},
		`"first" is not the number of a story or spike`:   {Number: "2", Before: "first"},
	} {
		move.Version = readItem(t, workspace, move.Number).Version
		checkRefused(t, "ChangeItemPosition()", errorOf(workspace.ChangeItemPosition(move)), says)
	}
	checkSameFiles(t, before)
	moveItem(t, workspace, core.ItemMove{Number: "1"})
	checkOrder(t, workspace, "2 1", "3")
}

func TestMovingAnItemLeavesTheVersionsReadOfTheItemsAroundItValid(t *testing.T) {
	workspace := newProject(t)
	read := createStory(t, workspace, "1", "a")
	createStory(t, workspace, "1", "b")
	moveItem(t, workspace, core.ItemMove{Number: "2", Before: "1"})

	now := readItem(t, workspace, "1")

	if now.Position == read.Position || now.Version != read.Version {
		t.Errorf("item = %+v, want another position and the version %s", now, read.Version)
	}
	if _, err := workspace.ChangeItem(core.ItemChange{Number: "1", Version: read.Version, Fields: map[string]any{"title": "c"}}); err != nil {
		t.Errorf("ChangeItem() error = %v", err)
	}
}

func TestAMoveDoesNotTakeThePlaceOfAnotherFile(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "a")
	writeByHand(t, "sample/it02/K001/notes.txt", "mine")
	version := readItem(t, workspace, "1").Version

	_, err := workspace.ChangeItemPosition(core.ItemMove{Number: "1", Version: version, Iteration: "2"})

	if err == nil || files(t)["acme/repo/sample/it02/K001/notes.txt"] != "mine" {
		t.Errorf("ChangeItemPosition() error = %v, want it refused and the file kept", err)
	}
	if _, err := os.Stat(pathOf("sample/it01/K001/README.md")); errors.Is(err, fs.ErrNotExist) {
		t.Error("the spike left its iteration")
	}
}
