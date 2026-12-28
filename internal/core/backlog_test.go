package core_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const (
	howToPlan = "xp move --iteration <number> 1, or change_item_iteration"
	always    = "an insane item is always in an iteration"
)

func putInBacklog(t *testing.T, workspace core.Workspace, item core.NewItem) core.Item {
	t.Helper()
	created, err := workspace.CreateStory(item)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func numbersOf[T any](items []T, number func(T) int) string {
	numbers := make([]string, len(items))
	for n, item := range items {
		numbers[n] = fmt.Sprint(number(item))
	}
	return strings.Join(numbers, ", ")
}

func TestAnItemWithOnlyATitleGoesToTheBacklog(t *testing.T) {
	workspace := newProject(t)
	for itemType, create := range map[string]func(core.NewItem) (core.Item, error){
		"story": workspace.CreateStory, "spike": workspace.CreateSpike, "bug": workspace.CreateBug,
	} {
		for _, iteration := range []string{"", "backlog"} {
			created, err := create(core.NewItem{Title: "a", Iteration: iteration})

			if err != nil || created.Type != itemType || created.Iteration != 0 || created.Status != "pending" || !strings.HasPrefix(created.Path, pathOf("sample/backlog")) || len(created.Problems) > 0 {
				t.Errorf("a %s created in %q = %+v, %v, want it in the backlog", itemType, iteration, created, err)
			}
			if answer, err := json.Marshal(created); err != nil || strings.Contains(string(answer), `"iteration"`) {
				t.Errorf("the answer is %s (%v), want no iteration in it", answer, err)
			}
			if read := readItem(t, workspace, fmt.Sprint(created.Number)); read.Version != created.Version {
				t.Errorf("read = %+v, want what was created", read)
			}
		}
	}
	if got := modelHere(t); !strings.HasPrefix(got, "5\n") {
		t.Errorf("the model = %q, want 5", got)
	}
	if log := lastCommits(t, "1"); !strings.HasPrefix(log, "sample backlog: ") {
		t.Errorf("log = %q", log)
	}
}

func TestRecordsWithNothingInTheBacklogStayInTheirModel(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")

	backlog := readBacklog(t, workspace)

	if answer, err := json.Marshal(backlog); err != nil || strings.Contains(string(answer), "unplanned") {
		t.Errorf("the answer is %s (%v), want nothing of a backlog", answer, err)
	}
	if _, err := os.Stat(pathOf("sample/backlog")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the backlog: %v, want none", err)
	}
	if got := modelHere(t); got != "" {
		t.Errorf("the model = %q, want none", got)
	}
}

func TestAnItemIsPlannedByItsMoveAndGoesBackWhilePending(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "a"})
	version := readItem(t, workspace, "1").Version

	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "1", Version: version, Iteration: "1"})),
		"story 1 cannot go to iteration 1 without acceptance_criteria", "xp edit 1, or change_item")
	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "1", Version: version, Iteration: "backlog"})), "story 1 is already in the backlog")
	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "1", Version: version, Iteration: "0"})), "iteration 0 does not exist")

	if _, err := workspace.ChangeItem(core.ItemChange{Number: "1", Version: version, Fields: map[string]any{"acceptance_criteria": "- [x] It works."}}); err != nil {
		t.Fatal(err)
	}
	planned := moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "2"})
	if planned.Iteration != 2 || planned.Path != pathOf("sample/it02/S001.md") {
		t.Errorf("planned = %+v, want it in iteration 2", planned)
	}
	back := moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "backlog"})
	if back.Iteration != 0 || back.Path != pathOf("sample/backlog/S001.md") {
		t.Errorf("back = %+v, want it in the backlog", back)
	}
	if log := lastCommits(t, "2"); log != "sample backlog: S001 moved from it02\nsample it02: S001 moved from backlog\n" {
		t.Errorf("log = %q", log)
	}

	moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "1"})
	started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "1", Version: started.Version, Iteration: "backlog"})), "only a pending story changes iteration")
}

func TestASpikeAndABugArePlannedOnlyWithWhatTheyNeed(t *testing.T) {
	workspace := newProject(t)
	spike, err := workspace.CreateSpike(core.NewItem{Title: "a"})
	if err != nil {
		t.Fatal(err)
	}
	bug, err := workspace.CreateBug(core.NewItem{Title: "b"})
	if err != nil {
		t.Fatal(err)
	}

	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "1", Version: spike.Version, Iteration: "1"})), "spike 1 cannot go to iteration 1 without uncertainties and time_box")
	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "2", Version: bug.Version, Iteration: "1"})), "bug 2 cannot go to iteration 1 without evidence")
}

func TestAnItemInTheBacklogDoesNotStartAndMayBeDiscardedOrDeleted(t *testing.T) {
	workspace := newProject(t)
	version := putInBacklog(t, workspace, core.NewItem{Title: "a"}).Version
	for status, says := range map[string]string{"in_progress": "it starts only in an iteration", "done": "it is concluded only in an iteration"} {
		checkRefused(t, "ChangeItemStatus()", errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: status})),
			"story 1 is in the backlog, and "+says, howToPlan)
	}
	deleteItem(t, workspace, "1")
	recovered, err := workspace.RecoverItem(core.ItemRecovery{Number: "1", Status: "pending"})
	if err != nil || recovered.Status != "pending" {
		t.Errorf("RecoverItem() = %+v, %v", recovered, err)
	}
	if discarded := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "b"}); discarded.Status != "discarded" || discarded.Iteration != 0 {
		t.Errorf("discarded = %+v, want it where it was", discarded)
	}
	if backlog := readBacklog(t, workspace); len(backlog.Unplanned) != 0 || len(backlog.Problems) != 0 {
		t.Errorf("backlog = %+v, want what was discarded in it no more", backlog)
	}
	for _, number := range []string{"1", "2"} {
		if closed := closeIteration(t, workspace, core.IterationClosing{Number: number}); closed.Ending != "finished" {
			t.Errorf("closed = %+v, want nothing of the backlog to count", closed)
		}
	}
}

func TestWhatIsInsaneIsAlwaysInAnIteration(t *testing.T) {
	workspace := newProject(t)
	plain := putInBacklog(t, workspace, core.NewItem{Title: "a", Priority: "high"})
	insane, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "b", Priority: "insane", AcceptanceCriteria: "- a"})
	if err != nil {
		t.Fatal(err)
	}
	before := files(t)

	for _, iteration := range []string{"", "backlog"} {
		checkRefused(t, "CreateStory()", errorOf(workspace.CreateStory(core.NewItem{Title: "c", Priority: "insane", Iteration: iteration})), `the story is missing the field "iteration"`, always)
	}
	checkRefused(t, "ChangeItem()", errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: plain.Version, Fields: map[string]any{"priority": "insane"}})), always, howToPlan)
	read, err := workspace.ReadItemFile(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	checkRefused(t, "ChangeItemFile()", errorOf(workspace.ChangeItemFile(core.FileChange{Number: "1", Read: read.Content, Content: strings.Replace(read.Content, "high", "insane", 1)})), always)
	checkRefused(t, "MoveItem()", errorOf(workspace.MoveItem(core.ItemMove{Number: "2", Version: insane.Version, Iteration: "backlog"})), "story 2 is insane, and "+always)

	checkSameFiles(t, before)
}

func TestTheBacklogComesAfterTheIterationsByPriorityAndNumberAndIsNeverNext(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "a", Priority: "low"})
	putInBacklog(t, workspace, core.NewItem{Title: "b"})
	if _, err := workspace.CreateBug(core.NewItem{Title: "c"}); err != nil {
		t.Fatal(err)
	}
	putInBacklog(t, workspace, core.NewItem{Title: "d", Priority: "high", DependsOn: []string{"1"}})

	backlog := readBacklog(t, workspace)
	if got := numbersOf(backlog.Unplanned, func(i core.BacklogItem) int { return i.Number }); got != "4, 2, 3, 1" || backlog.Next != 0 || backlog.UnplannedItems != 4 {
		t.Errorf("unplanned = %s of %d, and next %d; want 4, 2, 3, 1 and none", got, backlog.UnplannedItems, backlog.Next)
	}

	createStory(t, workspace, "1", "e")
	if next := readBacklog(t, workspace).Next; next != 5 {
		t.Errorf("next = %d, want the one of the iteration", next)
	}
	number := func(i core.ListedItem) int { return i.Number }
	if all, err := workspace.ReadItems(core.ItemFilter{}); err != nil || numbersOf(all.Items, number) != "5, 4, 2, 3, 1" {
		t.Errorf("the items = %+v (%v), want the backlog after the iterations", all.Items, err)
	}
	only, err := workspace.ReadItems(core.ItemFilter{Iteration: "backlog"})
	if got := numbersOf(only.Items, number); err != nil || got != "4, 2, 3, 1" {
		t.Errorf("the items of the backlog = %s (%v)", got, err)
	}
	for _, status := range []string{"", "all"} {
		found, err := workspace.SearchItems("e", core.ItemFilter{Status: status})
		if err != nil || len(found.Items) != 1 {
			t.Errorf("SearchItems() = %+v, %v", found, err)
		}
		found, err = workspace.SearchItems("d", core.ItemFilter{Status: status})
		if err != nil || len(found.Items) != 1 || found.Items[0].Iteration != 0 {
			t.Errorf("SearchItems() = %+v, %v, want the one of the backlog", found, err)
		}
	}
	for call, err := range map[string]error{
		"ReadIteration()":   errorOf(workspace.ReadIteration("", "backlog", "")),
		"CloseIteration()":  errorOf(workspace.CloseIteration(core.IterationClosing{Number: "backlog"})),
		"ChangeIteration()": errorOf(workspace.ChangeIteration(core.IterationChange{Number: "backlog", Title: "a"})),
		"ReadFolder()":      errorOf(workspace.ReadFolder("", "backlog")),
	} {
		checkRefused(t, call, err, "the backlog is not an iteration", "xp list items --iteration backlog")
	}
}

func TestTheCriteriaOfTheBacklogAreLeftOnlyToWhoAsksForThem(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "a", AcceptanceCriteria: "- (client) b"})
	if waiting := readBacklog(t, workspace).WaitingValidations; waiting != 0 {
		t.Errorf("%d validations wait, want none before the item is planned", waiting)
	}
	for want, filter := range map[int][]core.CriteriaFilter{0: {{}}, 1: {{Iteration: "backlog"}, {Item: "1"}}} {
		for _, one := range filter {
			if left, err := workspace.ReadCriteriaLeft(one); err != nil || len(left.Items) != want {
				t.Errorf("ReadCriteriaLeft(%+v) = %+v, %v, want %d items", one, left, err, want)
			}
		}
	}
}

func TestAnItemThatWaitsForOneThatIsNotPlannedIsPointedAt(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "a", Priority: "low"})
	if _, err := workspace.CreateStory(core.NewItem{Iteration: "2", Title: "b", Priority: "low", AcceptanceCriteria: "- a", DependsOn: []string{"1"}}); err != nil {
		t.Fatal(err)
	}
	putInBacklog(t, workspace, core.NewItem{Title: "c", Priority: "low", DependsOn: []string{"2"}})

	checkProposals(t, workspace, "2 is in iteration 2, but depends on 1, which is in the backlog; move 2 to the backlog, move 1 to iteration 2, or take 1 out of what 2 depends on")
	if backlog := readBacklog(t, workspace); backlog.Next != 0 || len(backlog.Iterations[1].Waiting) != 1 {
		t.Errorf("backlog = %+v, want 2 waiting", backlog)
	}
	whole, err := workspace.ReadIteration("", "2", "")
	if err != nil || len(whole.Proposals) != 1 {
		t.Errorf("proposals = %q (%v), want the one of the iteration", whole.Proposals, err)
	}
}

func TestAnInsaneItemIsNotProposedForTheBacklog(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "a", Priority: "high"})
	if _, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "b", Priority: "insane", AcceptanceCriteria: "- a", DependsOn: []string{"1"}}); err != nil {
		t.Fatal(err)
	}

	check, err := workspace.Check("")
	if err != nil || !slices.Contains(check.Proposals, "2 is in iteration 1, but depends on 1, which is in the backlog; move 1 to iteration 1, or take 1 out of what 2 depends on") {
		t.Errorf("proposals = %q (%v)", check.Proposals, err)
	}
}

func TestAnItemStartedOrMadeInsaneInTheBacklogByHandIsToldAndGoesToAnIteration(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "a", AcceptanceCriteria: "- [x] a"})
	replaceByHand(t, "sample/backlog/S001.md", "status: pending", "status: in_progress\npriority: insane")

	backlog := readBacklog(t, workspace)
	if len(backlog.Problems) != 1 || backlog.Next != 0 || backlog.Unplanned[0].Status != "in_progress" {
		t.Errorf("backlog = %+v, want what is wrong told", backlog)
	}

	if moved := moveItem(t, workspace, core.ItemMove{Number: "1", Iteration: "1"}); moved.Status != "in_progress" || moved.Iteration != 1 || len(moved.Problems) > 0 {
		t.Errorf("moved = %+v, want it as it was in the iteration", moved)
	}
}

func TestTheFolderOfAProjectHasItsBacklog(t *testing.T) {
	workspace := projectToEdit(t)
	putInBacklog(t, workspace, core.NewItem{Title: "Six"})
	putInBacklog(t, workspace, core.NewItem{Title: "Seven"})
	read, saved := readFolder(t, workspace, "")
	saved["backlog/S006.md"] = strings.Replace(saved["backlog/S006.md"], "Six", "Six, edited", 1)
	take(saved, "it01/S001.md", "backlog/S001.md")
	take(saved, "it01/K004/README.md", "backlog/K004/README.md")
	take(saved, "it01/K004/probe.py", "backlog/K004/probe.py")
	take(saved, "it01/K004/lib/a.py", "backlog/K004/lib/a.py")
	take(saved, "backlog/S007.md", "it02/S007.md")
	saved["it02/S007.md"] = strings.Replace(saved["it02/S007.md"], "status: pending", "status: pending\npriority: insane", 1) + "\n## Acceptance criteria\n\n- [ ] One\n"
	saved["backlog/idea.md"] = "---\ntitle: Eight\n---\n"

	done := changeFolder(t, workspace, read, saved)

	checkDone(t, done, "story 6 of 0 changed title", "story 7 of 2 moved priority, text", "spike 4 of 0 moved", "story 1 of 0 moved", "story 8 of 0 created backlog/idea.md")
	now := files(t)
	if now["acme/repo/sample/backlog/K004/probe.py"] != "old" || now["acme/repo/sample/backlog/K004/lib/a.py"] != "a" {
		t.Error("the code did not go with its spike")
	}
	if status := gittest.Git(t, repository(), "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want all committed", status)
	}
}

func TestWhatTheBacklogRefusesIsToldInTheFileOfTheFolder(t *testing.T) {
	workspace := newProject(t)
	putInBacklog(t, workspace, core.NewItem{Title: "One"})
	putInBacklog(t, workspace, core.NewItem{Title: "Two"})
	if _, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Three", Priority: "insane", AcceptanceCriteria: "- a"}); err != nil {
		t.Fatal(err)
	}
	read, saved := readFolder(t, workspace, "")
	before := files(t)
	take(saved, "backlog/S001.md", "it01/S001.md")
	saved["backlog/S002.md"] = strings.Replace(saved["backlog/S002.md"], "status: pending", "status: pending\npriority: insane", 1)
	take(saved, "it01/S003.md", "backlog/S003.md")
	saved["backlog/idea.md"] = "---\ntitle: Four\npriority: insane\n---\n"

	_, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))

	refused, _ := errors.AsType[core.NotAcceptedIn](err)
	for file, says := range map[string]string{
		"it01/S001.md": "without acceptance_criteria", "backlog/S002.md": always, "backlog/S003.md": always, "backlog/idea.md": always,
	} {
		if len(refused[file]) != 1 || !strings.Contains(refused[file].Error(), says) {
			t.Errorf("%s is refused with %v, want %q", file, refused[file], says)
		}
	}
	checkSameFiles(t, before)
}
