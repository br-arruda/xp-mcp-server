package core_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const machine = "The other machine is not ready"

func block(t *testing.T, workspace core.Workspace, number, reason string) core.Item {
	t.Helper()
	item, err := changeFields(workspace, t, number, map[string]any{"blocked": reason})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestAnItemOfAnyTypeIsBlockedWithTheReasonAndSinceWhenAndAnEmptyReasonTakesBothAway(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	createSpike(t, workspace, "1", "a")
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	for _, number := range []string{"1", "2", "3"} {
		blocked := block(t, workspace, number, machine)
		if blocked.Blocked != machine || blocked.BlockedAt == "" || blocked.BlockedAt != blocked.UpdatedAt || blocked.Status != "pending" {
			t.Errorf("blocked = %+v, want it pending, with the reason and since when", blocked)
		}

		another := block(t, workspace, number, "The service is down")
		if another.Blocked != "The service is down" || another.BlockedAt != blocked.BlockedAt {
			t.Errorf("with another reason = %+v, want the date of the first, %s", another, blocked.BlockedAt)
		}

		free := block(t, workspace, number, "")
		if free.Blocked != "" || free.BlockedAt != "" {
			t.Errorf("with no reason = %+v, want no block", free)
		}
	}
	if story := files(t)[storyFile]; strings.Contains(story, "blocked") {
		t.Errorf("the file is\n%s\nwant nothing of the block", story)
	}
}

func TestABlockWithABlankReasonIsRefused(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	before := files(t)

	_, err := changeFields(workspace, t, "1", map[string]any{"blocked": " \n"})

	checkRefused(t, "ChangeItem()", err, `a block needs a reason in the argument "blocked"`)
	checkSameFiles(t, before)
}

func TestABlockedItemInProgressGoesBackToWhereItWasAndItsEndTakesTheBlockAway(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "")
	started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "ana"})

	blocked := block(t, workspace, "1", machine)
	free := block(t, workspace, "1", "")

	for _, item := range []core.Item{blocked, free} {
		if item.Status != "in_progress" || item.StartedAt != started.StartedAt || item.StartedBy != "ana" {
			t.Errorf("item = %+v, want it in progress as it was", item)
		}
	}
	block(t, workspace, "1", machine)
	if stopped := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "pending"}); stopped.Blocked != machine || stopped.BlockedAt == "" {
		t.Errorf("back to pending = %+v, want it blocked still", stopped)
	}
	block(t, workspace, "2", machine)
	for _, end := range []core.StatusChange{{Number: "1", Status: "done"}, {Number: "2", Status: "discarded", Reason: "Not wanted"}} {
		if ended := changeStatus(t, workspace, end); ended.Blocked != "" || ended.BlockedAt != "" {
			t.Errorf("%s = %+v, want no block", end.Status, ended)
		}
		if file := files(t)[fmt.Sprintf("acme/repo/sample/it01/S00%s.md", end.Number)]; strings.Contains(file, "blocked") {
			t.Errorf("the file is\n%s\nwant nothing of the block", file)
		}
	}
}

func TestABlockIsWrittenAndTakenAwayInTheFileAndXPKeepsItsDate(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	save := func(pairs ...string) (core.Item, error) {
		t.Helper()
		read := readFile(t, workspace, "1")
		return saveFile(workspace, read, edited(t, read.Content, pairs...))
	}

	blocked, err := save("title: Story\n", "title: Story\nblocked: "+machine+"\n")
	if err != nil || blocked.Blocked != machine || blocked.BlockedAt == "" || blocked.BlockedAt != blocked.UpdatedAt {
		t.Fatalf("ChangeItemFile() = %+v, %v, want the block with its date", blocked, err)
	}
	date := "blocked_at: " + blocked.BlockedAt + "\n"
	if another, err := save(machine, "The service is down", date, ""); err != nil || another.BlockedAt != blocked.BlockedAt {
		t.Errorf("ChangeItemFile() = %+v, %v, want the date of the first", another, err)
	}
	_, err = save(date, "blocked_at: 2026-01-31\n")
	checkRefused(t, "ChangeItemFile()", err, `the field "blocked_at" is written by xp alone; put back "`+blocked.BlockedAt+`"`, `xp edit --blocked <reason> 1`)
	_, err = save("blocked: The service is down\n", "blocked:\n")
	checkRefused(t, "ChangeItemFile()", err, `the field "blocked" is empty; write what the story waits for, or take it out`)

	for _, withItsDate := range []bool{false, true} {
		taken := []string{"blocked: The service is down\n", ""}
		if withItsDate {
			taken = append(taken, "blocked_at: "+readItem(t, workspace, "1").BlockedAt+"\n", "")
		}
		if free, err := save(taken...); err != nil || free.Blocked != "" || strings.Contains(files(t)[storyFile], "blocked") {
			t.Errorf("ChangeItemFile() = %+v, %v, want no block in\n%s", free, err, files(t)[storyFile])
		}
		block(t, workspace, "1", "The service is down")
	}
}

func TestANewFileOfAFolderMayBeBlocked(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "1")
	saved["S9.md"] = "---\ntitle: Nine\nblocked: " + machine + "\n---\n\n## Acceptance criteria\n\n- a\n"

	changeFolder(t, workspace, read, saved)

	if nine := readItem(t, workspace, "9"); nine.Blocked != machine || nine.BlockedAt == "" {
		t.Errorf("the new item = %+v, want it blocked since now", nine)
	}
}
