package core_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnIterationIsCreatedOpenWithTheNextNumberAndATitle(t *testing.T) {
	workspace := newProject(t)

	third := createIteration(t, workspace, "Third")

	want := core.Iteration{Project: "sample", Number: 3, Title: "Third", Status: "open", CreatedAt: third.CreatedAt, Path: pathOf("sample/it03/iteration.md")}
	if third != want || third.CreatedAt == "" {
		t.Errorf("CreateIteration() = %+v, want %+v", third, want)
	}
	if log := lastCommits(t, "1"); log != "sample it03: created\n" {
		t.Errorf("log = %q", log)
	}
	checkRefused(t, "CreateIteration()", errorOf(workspace.CreateIteration(core.NewIteration{})), `the iteration is missing the field "title"`)
}

func TestTheTitleOfAnOpenIterationChangesInOneCommitWithTheRulesOfTheCreation(t *testing.T) {
	workspace := newProject(t)

	changed, err := workspace.ChangeIteration(core.IterationChange{Number: "it01", Title: "Renamed"})

	if err != nil || changed.Number != 1 || changed.Title != "Renamed" || changed.Status != "open" {
		t.Errorf("ChangeIteration() = %+v, %v, want iteration 1 open with the new title", changed, err)
	}
	if log := lastCommits(t, "1"); log != "sample it01: title changed\n" {
		t.Errorf("log = %q", log)
	}
	before := files(t)
	checkRefused(t, "without a title", errorOf(workspace.ChangeIteration(core.IterationChange{Number: "1"})), `the iteration is missing the field "title"`)
	checkSameFiles(t, before)
	closed := closeIteration(t, workspace, core.IterationClosing{Number: "1"})
	before = files(t)
	checkRefused(t, "of a closed one", errorOf(workspace.ChangeIteration(core.IterationChange{Number: "1", Title: "Late"})),
		"iteration 1 is closed since "+core.LocalTime(closed.ClosedAt)+"; only the text of a closed iteration still changes")
	checkSameFiles(t, before)
}

func TestAnIterationWithEveryItemDoneOrWithNoneClosesFinished(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done", Findings: "It does."})

	for _, number := range []string{"1", "it02"} {
		closed := closeIteration(t, workspace, core.IterationClosing{Number: number})
		if closed.Status != "closed" || closed.Ending != "finished" || closed.ClosedAt == "" || closed.Reason != "" {
			t.Errorf("CloseIteration(%s) = %+v, want it finished", number, closed)
		}
	}
	if backlog := readBacklog(t, workspace); len(backlog.Iterations) != 0 {
		t.Errorf("ReadBacklog() = %+v, want two closed", backlog)
	}
	if log := lastCommits(t, "1"); log != "sample it02: closed\n" {
		t.Errorf("log = %q", log)
	}
	if item := readItem(t, workspace, "1"); item.Status != "done" {
		t.Errorf("item of the closed iteration = %+v, want it still read", item)
	}
}

func TestAnIterationThatCannotCloseSaysWhyAndStaysOpen(t *testing.T) {
	workspace := newProject(t)
	for range 3 {
		createStory(t, workspace, "1", "Story")
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "discarded", Reason: "Obsolete"})
	checkRefused(t, "with open items", errorOf(workspace.CloseIteration(core.IterationClosing{Number: "1"})),
		"iteration 1 still has open items: story 1 (in_progress), story 2 (pending); it closes only when each is done or discarded")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})

	_, noReason := workspace.CloseIteration(core.IterationClosing{Number: "1"})
	var needed core.ArgumentError
	if !errors.As(noReason, &needed) || needed.Argument != "reason" {
		t.Errorf("CloseIteration() without a reason error = %v, want one that needs it", noReason)
	}
	checkRefused(t, "with a reason for nothing", errorOf(workspace.CloseIteration(core.IterationClosing{Number: "2", Reason: "a"})), "applies only to closing")
	closed := closeIteration(t, workspace, core.IterationClosing{Number: "1", Reason: "3 was obsolete"})
	if closed.Ending != "ended" || closed.Reason != "3 was obsolete" {
		t.Errorf("CloseIteration() = %+v, want it ended with the reason", closed)
	}
	checkRefused(t, "twice", errorOf(workspace.CloseIteration(core.IterationClosing{Number: "1"})),
		"iteration 1 is closed since "+core.LocalTime(closed.ClosedAt)+"; a closed iteration never reopens")
}

func TestTheIterationsAreListedWithHowManyItemsEachHasInEachStatus(t *testing.T) {
	workspace := newProject(t)
	for range 5 {
		createStory(t, workspace, "1", "Story")
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	deleteItem(t, workspace, "4")
	second := closeIteration(t, workspace, core.IterationClosing{Number: "2"})

	all, err := workspace.ReadIterations(core.IterationFilter{})

	// The list says the project once.
	second.Project = ""
	first := core.Iteration{Number: 1, Title: "First", Status: "open", CreatedAt: all.Iterations[0].CreatedAt, Path: pathOf("sample/it01/iteration.md")}
	want := core.Iterations{Project: "sample", Iterations: []core.ListedIteration{
		{Iteration: first, IterationPoints: core.IterationPoints{ItemsWithoutEstimate: 3}, PendingItems: 1, ReadyItems: 1, InProgressItems: 1, StartedItems: 1, DoneItems: 1, DiscardedItems: 1}, {Iteration: second},
	}}
	if err != nil || !reflect.DeepEqual(all, want) {
		t.Errorf("ReadIterations() = %+v, %v, want %+v", all, err, want)
	}
	if closed, err := workspace.ReadIterations(core.IterationFilter{Status: "closed"}); err != nil || len(closed.Iterations) != 1 || closed.Iterations[0].Number != 2 {
		t.Errorf("ReadIterations(closed) = %+v, %v, want only 2", closed, err)
	}
	checkRefused(t, "ReadIterations()", errorOf(workspace.ReadIterations(core.IterationFilter{Status: "done"})), `unknown iteration status "done"; use one of "open", "closed"`)
}

func TestTheItemsAreListedInTheOrderOfTheBacklogAndNarrowedByTheFilters(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "2", "Later")
	createStory(t, workspace, "1", "Done")
	createSpike(t, workspace, "1", "Still open")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})

	all, err := workspace.ReadItems(core.ItemFilter{})

	want := core.Items{Project: "sample", Items: []core.ListedItem{
		{Iteration: 1, Status: "pending", Type: "spike", Priority: "normal", ItemLine: core.ItemLine{Number: 3, Title: "Still open", TimeBox: "2h", State: "ready"}},
		{Iteration: 1, Status: "done", Type: "story", Priority: "normal", ItemLine: core.ItemLine{Number: 2, Title: "Done", State: "done"}},
		{Iteration: 2, Status: "pending", Type: "story", Priority: "normal", ItemLine: core.ItemLine{Number: 1, Title: "Later", State: "ready"}},
	}}
	for n := range min(len(all.Items), len(want.Items)) {
		if all.Items[n].CreatedAt == "" {
			t.Errorf("the item %d of the list has no date of creation", all.Items[n].Number)
		}
		want.Items[n].CreatedAt = all.Items[n].CreatedAt
	}
	if err != nil || !reflect.DeepEqual(all, want) {
		t.Errorf("ReadItems() = %+v, %v, want %+v", all, err, want)
	}
	for _, c := range []struct {
		filter  core.ItemFilter
		numbers []int
	}{
		{core.ItemFilter{Type: "story"}, []int{2, 1}}, {core.ItemFilter{Status: "pending"}, []int{3, 1}},
		{core.ItemFilter{Iteration: "it01", Status: "pending"}, []int{3}}, {core.ItemFilter{Type: "spike", Status: "done"}, nil},
	} {
		items, err := workspace.ReadItems(c.filter)
		var numbers []int
		for _, item := range items.Items {
			numbers = append(numbers, item.Number)
		}
		if err != nil || !reflect.DeepEqual(numbers, c.numbers) {
			t.Errorf("ReadItems(%+v) = %v, %v, want %v", c.filter, numbers, err, c.numbers)
		}
	}
	checkRefused(t, "ReadItems()", errorOf(workspace.ReadItems(core.ItemFilter{Status: "open"})), `unknown item status "open"`)
	checkRefused(t, "ReadItems()", errorOf(workspace.ReadItems(core.ItemFilter{Iteration: "7"})), "iteration 7 does not exist")
	whole, err := workspace.ReadIteration("", "1", "")
	if err != nil || whole.Project != "sample" || whole.Title != "First" || !reflect.DeepEqual(whole.Items, all.Items[:2]) {
		t.Errorf("ReadIteration() = %+v, %v, want it with its two items", whole, err)
	}
}

func TestAnIterationThatCannotBeReadIsInTheBacklogWithItsItemsAndTakesNoOther(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Kept in sight")
	replaceByHand(t, "sample/it01/iteration.md", "status: open", "status: begun")

	backlog := readBacklog(t, workspace)

	if len(backlog.Iterations) != 2 || len(backlog.Iterations[0].Items()) != 1 || len(backlog.Problems) != 1 {
		t.Errorf("ReadBacklog() = %+v, want the broken iteration with its story and its problem", backlog)
	}
	_, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "a"})
	checkRefused(t, "CreateStory()", err, "corrected by hand first", filepath.FromSlash("it01/iteration.md:3: "))
	whole, err := workspace.ReadIteration("", "2", "")
	if err != nil || len(whole.Problems) != 0 {
		t.Errorf("ReadIteration(2) = %+v, %v, want no problem of the other", whole, err)
	}
}
