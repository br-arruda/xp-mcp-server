package core_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// It creates the stories of an iteration, each from its priority and the numbers that it depends on.
func createStories(t *testing.T, workspace core.Workspace, iteration string, stories ...string) {
	t.Helper()
	for _, story := range stories {
		priority, dependsOn, _ := strings.Cut(story, " ")
		_, err := workspace.CreateStory(core.NewItem{
			Iteration: iteration, Title: "a", AcceptanceCriteria: "- [x] a", Priority: priority, DependsOn: strings.Fields(dependsOn),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func checkOrder(t *testing.T, workspace core.Workspace, want ...string) {
	t.Helper()
	var got []string
	for _, iteration := range readBacklog(t, workspace).Iterations {
		var items []string
		for _, item := range iteration.Items() {
			items = append(items, strings.TrimSuffix(fmt.Sprintf("%d%v", item.Number, item.Needs), "[]"))
		}
		got = append(got, strings.Join(items, ", "))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

func TestWhatIsInProgressComesFirstThenWhatIsReadyThenWhatWaitsEachByItsPriorityAndItsNumber(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "low", "", "high 1", "normal", "high", " 1 2", "low", "high 6", "", " 9")
	changeStatus(t, workspace, core.StatusChange{Number: "7", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "9", Status: "done"})

	checkOrder(t, workspace, "2, 7, 5, 4, 10, 1, 3[1], 6[1 2], 8[6]", "")

	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	checkOrder(t, workspace, "2, 7, 3, 5, 4, 10, 6[2], 8[6]", "")
}

func TestInsaneComesBeforeHighAndIsTheNext(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "high", "insane", "low")

	checkOrder(t, workspace, "3, 2, 1, 4", "")
	if next := readBacklog(t, workspace).Next; next != 3 {
		t.Errorf("next = %d, want 3", next)
	}
}

func TestAnInsaneItemThatCanBeTakenIsAlwaysTheNextWhateverItsIteration(t *testing.T) {
	workspace := newProject(t)
	next := func(want int) {
		t.Helper()
		if got := readBacklog(t, workspace).Next; got != want {
			t.Errorf("next = %d, want %d", got, want)
		}
	}
	start := func(number string) {
		t.Helper()
		changeStatus(t, workspace, core.StatusChange{Number: number, Status: "in_progress"})
	}
	createStories(t, workspace, "1", "high", "")
	createBug(t, workspace, core.NewItem{Iteration: "1", Priority: "high"})
	start("2")
	start("3")
	createStories(t, workspace, "2", "high", "insane 1")
	next(3)
	createStories(t, workspace, "2", "insane")
	next(6)
	createStories(t, workspace, "1", "insane")
	next(7)
	start("6")
	next(6)
	createBug(t, workspace, core.NewItem{Iteration: "2", Priority: "insane"})
	next(8)
	checkOrder(t, workspace, "7, 3, 2, 1", "8, 6, 5[1], 4")
	if whole, err := workspace.ReadIteration("", "2", ""); err != nil || whole.Items[0].Number != 8 || whole.Items[1].Number != 6 || whole.Items[2].Number != 5 {
		t.Errorf("items = %+v, %v, want the insane ones first, and of them the bug", whole.Items, err)
	}

	t.Setenv("XP_HOST", "desk")
	start("8")
	t.Setenv("XP_HOST", "laptop")
	next(6)
	for _, number := range []string{"6", "7"} {
		if _, err := changeFields(workspace, t, number, map[string]any{"blocked": "The supplier answers"}); err != nil {
			t.Fatal(err)
		}
	}
	next(3)
}

func TestTheOtherPrioritiesOrderOnlyInsideTheIteration(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "lowest")
	createStories(t, workspace, "2", "high")

	if next := readBacklog(t, workspace).Next; next != 1 {
		t.Errorf("next = %d, want 1, of the iteration before", next)
	}
}

func TestLowestComesAfterLow(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "lowest", "low", "")

	checkOrder(t, workspace, "3, 2, 1", "")
}

func TestAnItemThatWaitsComesAfterThoseItWaitsForWhateverTheirPriorities(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "2", "")
	createStories(t, workspace, "1", "high 3", "low 4", " 1", "high 4")

	checkOrder(t, workspace, "4[1], 5[4], 3[4], 2[3]", "1")
}

func TestADependencyThatCannotBeDoneOrACircleLeavesTheItemsInSightWaiting(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "", "high 1", "high 2", "high 40", "high 8", " 6", " 7", "low 8")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	deleteItem(t, workspace, "2")

	checkOrder(t, workspace, "3[1], 4[2], 5[40], 6[8], 7[6], 8[7], 9[8]", "")
	if problems := readBacklog(t, workspace).Problems; len(problems) != 0 {
		t.Errorf("problems = %v, want none yet", problems)
	}
}

func TestWhatWaitsForACircleComesAfterTheItemOfItThatItNeeds(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "high 2", " 3", " 2")

	checkOrder(t, workspace, "2[3], 1[2], 3[2]", "")
}

func TestAnItemInProgressSaysWhatItStillNeedsAndADoneOneNothing(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", " 1", " 1")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "done"})

	whole, err := workspace.ReadIteration("", "1", "")

	var got []string
	for _, item := range whole.Items {
		got = append(got, fmt.Sprint(item.Number, item.Priority, item.Status, item.Needs))
	}
	if done := whole.Items[2]; whole.Items[0].StartedOn != "laptop" || whole.Items[0].StartedAt == "" || done.StartedOn != "" || done.StartedAt != "" {
		t.Errorf("items = %+v, want where and when only of the one in progress", whole.Items)
	}
	if want := []string{"2normalin_progress[1]", "1normalpending[]", "3normaldone[]"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("items = %q (%v), want %q", got, err, want)
	}
}

func TestAnItemWhoseStatusCannotBeReadComesBeforeTheClosedOnes(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "high", " 4", "", "")
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "done"})
	replaceByHand(t, "sample/stories/S001.md", "status: pending", "status: waiting")

	items, err := workspace.ReadItems(core.ItemFilter{})

	var got []int
	for _, item := range items.Items {
		got = append(got, item.Number)
	}
	if want := []int{2, 3, 1, 4}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("items = %v (%v), want %v", got, err, want)
	}
}

func TestTheBacklogSaysWhatToTakeNext(t *testing.T) {
	workspace := newProject(t)
	next := func(want int) {
		t.Helper()
		if got := readBacklog(t, workspace).Next; got != want {
			t.Errorf("next = %d, want %d", got, want)
		}
	}
	next(0)
	createStories(t, workspace, "1", " 2")
	createStories(t, workspace, "2", "low", "high")
	next(3)
	createStories(t, workspace, "1", "low", "")
	next(5)
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	next(2)
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "in_progress"})
	next(4)
}

func TestAnItemWithAProblemInItsFileIsNeverTheNextOne(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "high 3", "high", "")
	createSpike(t, workspace, "1", "b")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})
	replaceByHand(t, "sample/stories/S001.md", "depends_on: [3]", "depends_on: 3")
	replaceByHand(t, "sample/stories/S002.md", "status:", "points: many\nstatus:")

	backlog := readBacklog(t, workspace)
	if backlog.Next != 3 || len(backlog.Iterations[0].Items()) != 4 || len(backlog.Problems) != 2 {
		t.Errorf("ReadBacklog() = %+v, want story 3 as the next and all the items", backlog)
	}

	writeByHand(t, "sample/stories/S003.md", "---\nstatus: pending\niteration: 2\n---\n# a\n\n## Acceptance criteria\n\na\n")
	if backlog := readBacklog(t, workspace); backlog.Next != 4 {
		t.Errorf("ReadBacklog() = %+v, want spike 4 as the next, for two files have the number 3", backlog)
	}
}

func TestTheAnswerOfTheBacklogHasOnlyWhatChoosingTheNextItemNeeds(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "high 1", "")
	createSpike(t, workspace, "1", "b")
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "in_progress", By: "agent 7"})
	createStories(t, workspace, "1", "")
	replaceByHand(t, "sample/stories/S005.md", "status: pending", "status: waiting")

	startedAtNight(t, "sample/spikes/K004/README.md", readItem(t, workspace, "4").StartedAt)

	backlog := readBacklog(t, workspace)
	backlog.Problems = nil

	answered, err := json.Marshal(backlog)
	want := `{"project":"sample","next":4,"iterations":[{"number":1,"title":"First","done_items":1,"points":0,"points_done":0,"items_without_estimate":4,` +
		`"in_progress":[{"number":4,"title":"b","time_box":"2h","started_on":"laptop","started_by":"agent 7","started_at":"2026-12-17T01:32:10.000Z","type":"spike"}],` +
		`"ready":[{"number":1,"title":"a"}],` +
		`"waiting":[{"number":2,"title":"a","needs":[1],"priority":"high"}],` +
		`"unknown_status":[{"number":5,"title":"a"}]},` +
		`{"number":2,"title":"Second","done_items":0,"points":0,"points_done":0,"items_without_estimate":0}]}`
	if err != nil || string(answered) != want {
		t.Errorf("the backlog is answered as\n%s (%v), want\n%s", answered, err, want)
	}
	if created := backlog.Iterations[0].InProgress[0].CreatedAt; created == "" {
		t.Error("the backlog does not say when the spike was created")
	}
}

func TestStartingAnItemBeforeWhatItDependsOnIsDoneWarnsAndIsNotRefused(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "", " 1 2 40", " 2")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	read := readItem(t, workspace, "3")

	started := changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})

	if want := "story 3 was started before what it depends on is done: 1, 40"; started.Status != "in_progress" || started.Warning != want {
		t.Errorf("started = %+v, want the warning %q", started, want)
	}
	if !reflect.DeepEqual(read.Needs, []int{1, 40}) || read.Warning != "" || readItem(t, workspace, "3").Warning != "" {
		t.Errorf("ReadItem() = %+v, want what it needs and no warning", read)
	}
	if ready := changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "in_progress"}); ready.Warning != "" || ready.Needs != nil {
		t.Errorf("started = %+v, want no warning", ready)
	}
	for _, status := range []string{"pending", "in_progress"} {
		changed := changeStatus(t, workspace, core.StatusChange{Number: "3", Status: status})
		if (changed.Warning != "") != (status == "in_progress") || len(changed.Needs) != 2 {
			t.Errorf("%s = %+v, want a warning only when it starts", status, changed)
		}
	}
	version := readItem(t, workspace, "3").Version
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	if now := readItem(t, workspace, "3"); now.Version != version || !reflect.DeepEqual(now.Needs, []int{40}) {
		t.Errorf("ReadItem() = %+v, want the version %s, as nothing of it changed", now, version)
	}
	if done := changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "done"}); done.Warning != "" {
		t.Errorf("done = %+v, want no warning", done)
	}
}
