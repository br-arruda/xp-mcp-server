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
		if file := files(t)[fmt.Sprintf("acme/repo/sample/stories/S00%s.md", end.Number)]; strings.Contains(file, "blocked") {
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

	blocked, err := save("status: pending\n", "status: pending\nblocked: "+machine+"\n")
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
	saved["stories/S9.md"] = "---\nblocked: " + machine + "\n---\n# Nine\n\n## Acceptance criteria\n\n- a\n"

	changeFolder(t, workspace, read, saved)

	if nine := readItem(t, workspace, "9"); nine.Blocked != machine || nine.BlockedAt == "" {
		t.Errorf("the new item = %+v, want it blocked since now", nine)
	}
}

func TestWhatIsBlockedIsApartInTheBacklogNeverTheNextAndHoldsBackWhatDependsOnIt(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "high", "", " 1", "low")
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "in_progress"})
	for _, number := range []string{"1", "4", "5"} {
		block(t, workspace, number, machine)
	}

	backlog := readBacklog(t, workspace)

	if backlog.Next != 2 {
		t.Errorf("next = %d, want 2, the only one that is ready", backlog.Next)
	}
	first := backlog.Iterations[0]
	var got []string
	for _, item := range first.Blocked {
		got = append(got, fmt.Sprintf("%d %s %q on %q: %s", item.Number, item.State, item.Status, item.StartedOn, item.Blocked))
		if item.BlockedAt == "" {
			t.Errorf("%d has no date", item.Number)
		}
	}
	want := []string{`5 blocked "" on "": ` + machine, `1 blocked "" on "": ` + machine, `4 blocked "in_progress" on "laptop": ` + machine}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocked =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(first.InProgress) != 0 || len(first.Ready) != 1 || len(first.Waiting) != 1 || first.OpenItems != 5 {
		t.Errorf("iteration = %+v, want each item in one group", first)
	}
	checkOrder(t, workspace, "5, 2, 1, 4, 3[1]", "")
	iterations, err := workspace.ReadIterations(core.IterationFilter{Status: "open"})
	if err != nil || iterations.Iterations[0].BlockedItems != 3 || iterations.Iterations[0].StartedItems != 0 || iterations.Iterations[0].ReadyItems != 1 ||
		iterations.Iterations[0].PendingItems != 4 || iterations.Iterations[0].InProgressItems != 1 {
		t.Errorf("ReadIterations() = %+v, %v, want the blocked ones apart, and the counts of each status", iterations, err)
	}
}

func TestABlockedItemIsNotStartedUntilItsBlockIsTakenAway(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "")
	start := func(number string, takeOver bool) (core.Item, error) {
		return workspace.ChangeItemStatus(core.StatusChange{Number: number, Version: readItem(t, workspace, number).Version, Status: "in_progress", TakeOver: takeOver})
	}
	if _, err := start("2", false); err != nil {
		t.Fatal(err)
	}
	blocked := block(t, workspace, "1", machine)
	block(t, workspace, "2", machine)
	before := files(t)

	_, pending := start("1", false)
	_, taken := start("2", true)

	checkRefused(t, "in_progress", pending, "story 1 is blocked: "+machine+" (since "+core.LocalTime(blocked.BlockedAt)+"); to start it", "with the yes of the person", `xp edit --blocked "" 1`, "change_item")
	checkRefused(t, "in_progress", taken, "story 2 is blocked: "+machine)
	checkSameFiles(t, before)
	block(t, workspace, "1", "")
	if started, err := start("1", false); err != nil || started.Status != "in_progress" {
		t.Errorf("started = %+v, %v, want it in progress", started, err)
	}
}

func TestTheListsAreNarrowedToWhatIsBlocked(t *testing.T) {
	workspace := newProject(t)
	for _, title := range []string{"a", "b", "c"} {
		if _, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: title, AcceptanceCriteria: "- a"}); err != nil {
			t.Fatal(err)
		}
	}
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	block(t, workspace, "1", machine)
	block(t, workspace, "3", machine)
	for status, want := range map[string]string{"blocked": "1 3", "pending": "2 1", "in_progress": "3"} {
		items, err := workspace.ReadItems(core.ItemFilter{Status: status})
		var got []string
		for _, item := range items.Items {
			got = append(got, fmt.Sprint(item.Number))
		}
		if err != nil || strings.Join(got, " ") != want {
			t.Errorf("ReadItems(%s) = %v, %v, want %s", status, got, err, want)
		}
	}
	left, err := workspace.ReadCriteriaLeft(core.CriteriaFilter{Status: "blocked"})
	if err != nil || len(left.Items) != 2 || left.Items[0].State != "blocked" ||
		left.Items[0].Status != "pending" || left.Items[0].Blocked != machine || left.Items[0].BlockedAt == "" {
		t.Errorf("ReadCriteriaLeft(blocked) = %+v, %v, want 1 and 3", left, err)
	}
	_, unknown := workspace.ReadItems(core.ItemFilter{Status: "waiting"})
	checkRefused(t, "ReadItems()", unknown, `"pending", "in_progress", "done", "discarded", "blocked"`)
}

func TestABlockedItemKeepsItsIterationFromClosingAndTheRefusalSaysWhy(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	blocked := block(t, workspace, "1", machine)

	_, err := workspace.CloseIteration(core.IterationClosing{Number: "1"})

	checkRefused(t, "CloseIteration()", err, "story 1 (pending, blocked: "+machine+" (since "+core.LocalTime(blocked.BlockedAt)+"))")
}

func TestTheEndOfABugDoesNotNameWhatIsBlockedToBeResumed(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "")
	createBug(t, workspace, core.NewItem{Iteration: "1"})
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	block(t, workspace, "1", machine)

	if bug := changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"}); bug.ToResume != `Interrupted, and to be resumed when bug 3 is closed: story 2, "a"` {
		t.Errorf("the start says %q, want only what can be resumed", bug.ToResume)
	}
}

func TestABlockOfOneHostAndAnotherChangeOfTheOtherAreBothKept(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStories(t, here, "1", "", "", "")
	there := h.on(t, "there")
	readBacklog(t, there)
	back := h.away(t)
	for _, number := range []string{"1", "2", "3"} {
		block(t, there, number, machine)
	}
	here = h.on(t, "here")
	if _, err := changeFields(here, t, "1", map[string]any{"priority": "high"}); err != nil {
		t.Fatal(err)
	}
	changeStatus(t, here, core.StatusChange{Number: "2", Status: "in_progress"})
	changeStatus(t, here, core.StatusChange{Number: "3", Status: "done"})
	back()
	for _, name := range []string{"there", "here"} {
		if _, err := h.on(t, name).Sync(); err != nil {
			t.Fatal(err)
		}
	}

	here = h.on(t, "here")
	if one := readItem(t, here, "1"); one.Priority != "high" || one.Blocked != machine || one.BlockedAt == "" {
		t.Errorf("1 = %+v, want both changes", one)
	}
	if two := readItem(t, here, "2"); two.Status != "in_progress" || two.StartedOn != "here" || two.Blocked != machine {
		t.Errorf("2 = %+v, want it in progress and blocked", two)
	}
	if three := readItem(t, here, "3"); three.Status != "done" || three.Blocked != "" || len(three.Problems) > 0 {
		t.Errorf("3 = %+v, want it done, and so with no block", three)
	}
}
