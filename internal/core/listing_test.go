package core_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheIterationsOfAProjectAreListedOpenAndClosedWithHowManyItemsEachHasInEachStatus(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	second := createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Discarded", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Deleted", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "4", Title: "Pending", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "2", Label: "S1", Title: "Started", Document: timeBoxed()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "discarded", Reason: "Obsolete"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "in_progress"})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}
	first, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Story 2 was obsolete"})
	if err != nil {
		t.Fatal(err)
	}

	all := readIterations(t, workspace, "")
	closed := readIterations(t, workspace, "closed")
	open := readIterations(t, workspace, "open")
	_, unknown := workspace.ReadIterations("", "finished")

	wantFirst := core.ListedIteration{Iteration: first, DoneItems: 1, DiscardedItems: 1}
	wantSecond := core.ListedIteration{Iteration: second, PendingItems: 1, InProgressItems: 1}
	if want := (core.Iterations{Project: "feature-a", Iterations: []core.ListedIteration{wantFirst, wantSecond}}); !reflect.DeepEqual(all, want) {
		t.Errorf("ReadIterations() = %+v, want %+v", all, want)
	}
	if len(closed.Iterations) != 1 || closed.Iterations[0].Label != "1" || len(open.Iterations) != 1 || open.Iterations[0].Label != "2" {
		t.Errorf("ReadIterations() closed = %+v and open = %+v, want only 1 and only 2", closed, open)
	}
	if want := `unknown iteration status "finished"; use one of "open", "closed"`; unknown == nil || unknown.Error() != want {
		t.Errorf("ReadIterations() with an unknown status error = %v, want %q", unknown, want)
	}
}

func readIterations(t *testing.T, workspace core.Workspace, status string) core.Iterations {
	t.Helper()
	iterations, err := workspace.ReadIterations("", status)
	if err != nil {
		t.Fatalf("ReadIterations() error = %v", err)
	}
	return iterations
}

func TestTheStoriesAndSpikesOfAProjectAreListedInTheOrderOfTheBacklogWithoutTheDeletedOnesAndNarrowedByTheFilters(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	estimated := map[string]any{"acceptance_criteria": []any{"It works."}, "points": float64(3)}
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "5", Title: "Later", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: estimated})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Deleted", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Discarded", Document: timeBoxed()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Moved first", Document: criteria()})
	moveItem(t, workspace, core.ItemMove{Label: "3", Before: "1"})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "discarded", Reason: "Obsolete"})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "2"}); err != nil {
		t.Fatal(err)
	}

	all := readItems(t, workspace, core.ItemFilter{})

	want := core.Items{Project: "feature-a", Items: []core.ListedItem{
		{Iteration: "1", BacklogItem: core.BacklogItem{Type: "story", Label: "3", Title: "Moved first", Status: "pending"}},
		{Iteration: "1", BacklogItem: core.BacklogItem{Type: "story", Label: "1", Title: "Done", Status: "done", Points: float64(3)}},
		{Iteration: "1", BacklogItem: core.BacklogItem{Type: "spike", Label: "S1", Title: "Discarded", Status: "discarded", TimeBox: "2h"}},
		{Iteration: "2", BacklogItem: core.BacklogItem{Type: "story", Label: "5", Title: "Later", Status: "pending"}},
	}}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("ReadItems() = %+v, want %+v", all, want)
	}
	for _, narrowed := range []struct {
		filter core.ItemFilter
		labels []string
	}{
		{core.ItemFilter{Type: "story"}, []string{"3", "1", "5"}},
		{core.ItemFilter{Type: "spike"}, []string{"S1"}},
		{core.ItemFilter{Iteration: "2"}, []string{"5"}},
		{core.ItemFilter{Status: "pending"}, []string{"3", "5"}},
		{core.ItemFilter{Iteration: "1", Status: "pending"}, []string{"3"}},
		{core.ItemFilter{Type: "spike", Status: "in_progress"}, []string{}},
	} {
		labels := []string{}
		for _, item := range readItems(t, workspace, narrowed.filter).Items {
			labels = append(labels, item.Label)
		}
		if !reflect.DeepEqual(labels, narrowed.labels) {
			t.Errorf("ReadItems(%+v) labels = %q, want %q", narrowed.filter, labels, narrowed.labels)
		}
	}
}

func TestListingItemsByAStatusOrAnIterationThatDoesNotExistIsRefusedSayingSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	for _, refused := range []struct {
		filter core.ItemFilter
		want   string
	}{
		{core.ItemFilter{Status: "deleted"}, `unknown item status "deleted"; use one of "pending", "in_progress", "done", "discarded"`},
		{core.ItemFilter{Iteration: "9"}, `iteration "9" does not exist in project "feature-a"`},
	} {
		if _, err := workspace.ReadItems(refused.filter); err == nil || err.Error() != refused.want {
			t.Errorf("ReadItems(%+v) error = %v, want %q", refused.filter, err, refused.want)
		}
	}
}

func readItems(t *testing.T, workspace core.Workspace, filter core.ItemFilter) core.Items {
	t.Helper()
	items, err := workspace.ReadItems(filter)
	if err != nil {
		t.Fatalf("ReadItems() error = %v", err)
	}
	return items
}

func TestAnIterationIsReadWholeWithItsRecordAndAllItsItemsInOrderExceptTheDeletedOnes(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Deleted", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Discarded", Document: timeBoxed()})
	createStory(t, workspace, core.NewItem{Iteration: "2", Label: "3", Title: "Elsewhere", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "discarded", Reason: "Obsolete"})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "2"}); err != nil {
		t.Fatal(err)
	}
	closed, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Spike S1 was obsolete"})
	if err != nil {
		t.Fatal(err)
	}

	read, err := workspace.ReadIteration("", "1")
	if err != nil {
		t.Fatalf("ReadIteration() error = %v", err)
	}
	_, unknown := workspace.ReadIteration("", "9")

	want := core.WholeIteration{Project: "feature-a", Iteration: closed, Items: []core.ListedItem{
		{Iteration: "1", BacklogItem: core.BacklogItem{Type: "story", Label: "1", Title: "Done", Status: "done"}},
		{Iteration: "1", BacklogItem: core.BacklogItem{Type: "spike", Label: "S1", Title: "Discarded", Status: "discarded", TimeBox: "2h"}},
	}}
	if !reflect.DeepEqual(read, want) {
		t.Errorf("ReadIteration() = %+v, want %+v", read, want)
	}
	if want := `iteration "9" does not exist in project "feature-a"`; unknown == nil || unknown.Error() != want {
		t.Errorf("ReadIteration() of an unknown label error = %v, want %q", unknown, want)
	}
}

func TestTheProjectsOfTheRepositoryAreListedWithTheirStatus(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	none, err := workspace.ReadProjects()
	if err != nil {
		t.Fatalf("ReadProjects() without projects error = %v", err)
	}
	createProject(t, workspace, "feature-b")
	createProject(t, workspace, "feature-a")

	listed, err := workspace.ReadProjects()
	if err != nil {
		t.Fatalf("ReadProjects() error = %v", err)
	}

	if want := (core.Projects{Projects: []core.ListedProject{}}); !reflect.DeepEqual(none, want) {
		t.Errorf("ReadProjects() without projects = %+v, want %+v", none, want)
	}
	want := core.Projects{Projects: []core.ListedProject{{Label: "feature-a", Status: "open"}, {Label: "feature-b", Status: "open"}}}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("ReadProjects() = %+v, want %+v", listed, want)
	}
}

func TestAFolderThatIsNotAProjectOfThisRepositoryIsListedWithItsProblemAndTheOthersAsUsual(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	elsewhere := gittest.NewCheckout(t, "git@other.example:acme/sample.git")
	createProject(t, openWorkspace(t, elsewhere), "feature-c")
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	copyFile(t, databaseOf(home, "feature-a"), databaseOf(home, "feature-a-copy"))
	leaveNotADatabase(t, databaseOf(home, "not-a-database"))

	listed, err := workspace.ReadProjects()
	if err != nil {
		t.Fatalf("ReadProjects() error = %v", err)
	}

	problems := map[string]string{}
	for _, project := range listed.Projects {
		problems[project.Label] = project.Status + "|" + project.Problem
	}
	want := map[string]string{
		"feature-a":      "open|",
		"feature-a-copy": `|the folder "feature-a-copy" holds the record of project "feature-a" and is not a project of this repository`,
		"feature-c":      `|project "feature-c" belongs to the repository other.example/acme/sample, not to example.com/acme/sample`,
	}
	unreadable := problems["not-a-database"]
	delete(problems, "not-a-database")
	if !reflect.DeepEqual(problems, want) || !strings.HasPrefix(unreadable, `|project "not-a-database" cannot be read: `) {
		t.Errorf("ReadProjects() status|problem by label = %q and %q for not-a-database, want %q and a problem saying it cannot be read",
			problems, unreadable, want)
	}
}
