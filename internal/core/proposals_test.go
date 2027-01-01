package core_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func checkProposals(t *testing.T, workspace core.Workspace, want ...string) {
	t.Helper()
	check, err := workspace.Check("")
	if err != nil || !reflect.DeepEqual(check.Proposals, want) {
		t.Errorf("proposals = %q (%v), want %q", check.Proposals, err, want)
	}
}

func TestAnItemOfLowerPriorityThanOneThatDependsOnItIsSaidOnce(t *testing.T) {
	for name, c := range map[string]struct{ stories, want []string }{
		"directly":                 {[]string{"low", "high 1"}, []string{"1 is low, but is needed by 2 (high); raise 1 or lower 2"}},
		"normal when it says none": {[]string{"", "high 1"}, []string{"1 is normal, but is needed by 2 (high); raise 1 or lower 2"}},
		"through one in the middle": {[]string{"low", "high 1", "high 2"}, []string{
			"1 is low, but is needed by 2 (high), 3 (high); raise 1 or lower 2, 3"}},
		"each that is in the way": {[]string{"low", " 1", "high 2"}, []string{
			"1 is low, but is needed by 3 (high), 2 (normal); raise 1 or lower 3, 2",
			"2 is normal, but is needed by 3 (high); raise 2 or lower 3"}},
		"by two paths":          {[]string{"", " 1", " 1", "high 2 3"}, []string{"1 is normal, but is needed by 4 (high); raise 1 or lower 4", "2 is normal, but is needed by 4 (high); raise 2 or lower 4", "3 is normal, but is needed by 4 (high); raise 3 or lower 4"}},
		"of the same or higher": {[]string{"high", " 1", " 2"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			createStories(t, workspace, "1", c.stories...)

			checkProposals(t, workspace, c.want...)
		})
	}
}

func TestWhatIsNotOpenJudgesNoPriority(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", " 1", "high 2", "", "high 4", "", "high 6")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "5", Status: "discarded", Reason: "a"})
	changeStatus(t, workspace, core.StatusChange{Number: "6", Status: "done"})

	checkProposals(t, workspace)
}

func TestNothingIsJudgedWhileAFileOfTheProjectHasAProblem(t *testing.T) {
	for name, breakByHand := range map[string]func(*testing.T){
		"a status that cannot be read": func(t *testing.T) { replaceByHand(t, "sample/stories/S002.md", "status: pending", "status: Pending") },
		"a name that is wrong":         func(t *testing.T) { renameByHand(t, "sample/stories/S001.md", "sample/stories/s001.md") },
		"a file of another iteration":  func(t *testing.T) { replaceByHand(t, "sample/iterations/02.md", "status: open", "status: opened") },
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			createStories(t, workspace, "1", "low", " 1", "low", "high 40")

			breakByHand(t)

			checkProposals(t, workspace)
			if whole, err := workspace.ReadIteration("", "1", ""); err != nil || whole.Proposals != nil {
				t.Errorf("iteration 1: proposals = %q (%v), want none", whole.Proposals, err)
			}
		})
	}
}

func TestAnOpenItemOfAClosedIterationIsNotJudgedAndHoldsBackNoOther(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "low", "high 3 40")
	createStories(t, workspace, "2", "low")
	replaceByHand(t, "sample/iterations/01.md", "status: open", "status: closed\nending: finished")

	checkProposals(t, workspace, "3 is low, and nothing open depends on it; it may leave iteration 2")
}

func TestACircleIsSaidOnceAndItsItemsAreNotComparedWithEachOther(t *testing.T) {
	for name, c := range map[string]struct{ stories, want []string }{
		"of two": {[]string{"low 2", "high 1"}, []string{"1, 2 depend on each other in a circle; take out one of the dependencies between them"}},
		"of three, with one that waits for it and one that it waits for": {[]string{"", " 1 4", "low 2", "high 3", "high 3"}, []string{
			"2, 3, 4 depend on each other in a circle; take out one of the dependencies between them",
			"1 is normal, but is needed by 4 (high), 5 (high); raise 1 or lower 4, 5",
			"2 is normal, but is needed by 5 (high); raise 2 or lower 5",
			"3 is low, but is needed by 5 (high); raise 3 or lower 5"}},
		"two apart": {[]string{" 4", " 3", " 2", " 1"}, []string{
			"1, 4 depend on each other in a circle; take out one of the dependencies between them",
			"2, 3 depend on each other in a circle; take out one of the dependencies between them"}},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			createStories(t, workspace, "1", c.stories...)

			checkProposals(t, workspace, c.want...)
		})
	}
}

func TestACircleWithWhatIsDoneHoldsNothing(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", " 2", " 1")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})

	checkProposals(t, workspace)
}

func TestADependencyThatWillNeverBeDoneIsSaid(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "", " 1 2 40", "", " 4")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "a"})
	deleteItem(t, workspace, "2")
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "done"})

	checkProposals(t, workspace,
		"3 depends on 1, which was discarded; take 1 out of what 3 depends on, or put another in its place",
		"3 depends on 2, which was deleted; take 2 out of what 3 depends on, or recover 2",
		"3 depends on 40, which does not exist; take 40 out of what 3 depends on, or correct the number")
}

func TestADependencyInALaterIterationIsSaid(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", " 2 4", "")
	createStories(t, workspace, "2", " 2", "", " 6", " 5")

	checkProposals(t, workspace,
		"5, 6 depend on each other in a circle; take out one of the dependencies between them",
		"1 is in iteration 1, but depends on 4, which is in iteration 2; move 1 to iteration 2, move 4 to iteration 1, or take 4 out of what 1 depends on")

	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "5", Status: "done"})
	checkProposals(t, workspace)
}

func TestAnItemStartedBeforeWhatItDependsOnIsSaidUntilThatIsDone(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", " 1", " 1")
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"})

	checkProposals(t, workspace,
		"2 is in progress, but depends on 1, which is not done; finish 1 first, or take it out of what 2 depends on")

	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	checkProposals(t, workspace)
}

func TestAnItemOfACircleHasNoOtherSentenceForBeingInIt(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "low 2")
	createStories(t, workspace, "2", "high 1")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})

	checkProposals(t, workspace, "1, 2 depend on each other in a circle; take out one of the dependencies between them")
}

func TestWhatIsLowAndNothingOpenDependsOnMayLeaveItsIteration(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "low", "low", "low", "low", "", "high")
	createStories(t, workspace, "2", "low 1", " 2", "low")
	changeStatus(t, workspace, core.StatusChange{Number: "8", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "done"})

	checkProposals(t, workspace,
		"2 is low, and nothing open depends on it; it may leave iteration 1",
		"7 is low, and nothing open depends on it; it may leave iteration 2",
		"9 is low, and nothing open depends on it; it may leave iteration 2")
}

func TestWhatIsLowestAndNothingOpenDependsOnMayLeaveItsIteration(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "lowest", "lowest", "low 2")

	checkProposals(t, workspace,
		"1 is lowest, and nothing open depends on it; it may leave iteration 1",
		"2 is lowest, but is needed by 3 (low); raise 2 or lower 3",
		"3 is low, and nothing open depends on it; it may leave iteration 1")
}

func TestAnIterationHasTheProposalsThatTouchItsItems(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "low", "")
	createStories(t, workspace, "2", "high 1", " 3", "low")
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "discarded", Reason: "a"})
	between := "1 is normal, but is needed by 4 (high); raise 1 or lower 4"

	for number, want := range map[string][]string{
		"1": {between, "2 is low, and nothing open depends on it; it may leave iteration 1"},
		"2": {between, "5 depends on 3, which was discarded; take 3 out of what 5 depends on, or put another in its place",
			"6 is low, and nothing open depends on it; it may leave iteration 2"},
	} {
		if whole, err := workspace.ReadIteration("", number, ""); err != nil || !reflect.DeepEqual(whole.Proposals, want) {
			t.Errorf("iteration %s: proposals = %q (%v), want %q", number, whole.Proposals, err, want)
		}
	}
}

func TestADependencyInALaterIterationIsSaidInBothIterations(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", " 2")
	createStories(t, workspace, "2", "")
	want := []string{"1 is in iteration 1, but depends on 2, which is in iteration 2; move 1 to iteration 2, move 2 to iteration 1, or take 2 out of what 1 depends on"}

	for _, number := range []string{"1", "2"} {
		if whole, err := workspace.ReadIteration("", number, ""); err != nil || !reflect.DeepEqual(whole.Proposals, want) {
			t.Errorf("iteration %s: proposals = %q (%v), want %q", number, whole.Proposals, err, want)
		}
	}
}
