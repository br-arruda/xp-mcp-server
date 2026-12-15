package core_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheBacklogHoldsTheOpenIterationsInTheOrderTheyWereCreated(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Created first"})
	closed := createIteration(t, workspace, core.NewIteration{Label: "1", Title: "Closed"})
	createIteration(t, workspace, core.NewIteration{Label: "0", Title: "Created last"})
	closeIterationBypassingTheProduct(t, databaseOf(home, "feature-a"), closed.ID)

	backlog := readBacklog(t, workspace, "")

	var labels []string
	for _, iteration := range backlog.Iterations {
		labels = append(labels, iteration.Label+" "+iteration.Title)
	}
	if len(labels) != 2 || labels[0] != "2 Created first" || labels[1] != "0 Created last" {
		t.Errorf("iterations of the backlog = %q, want 2 then 0, without the closed one", labels)
	}
}

func TestTheBacklogNamesTheProjectItWasReadFromWhetherGivenOrTheOnlyOpenOne(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	chosen := readBacklog(t, workspace, "")
	createProject(t, workspace, "feature-b")
	named := readBacklog(t, workspace, "feature-b")

	if chosen.Project != "feature-a" || named.Project != "feature-b" {
		t.Errorf("project of the backlog = %q without a label and %q given feature-b, want feature-a and feature-b",
			chosen.Project, named.Project)
	}
}

func TestTheBacklogOfAProjectWithoutIterationsIsAnEmptyList(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	backlog := readBacklog(t, workspace, "feature-a")

	if backlog.Iterations == nil || len(backlog.Iterations) != 0 {
		t.Errorf("iterations of the backlog = %#v, want an empty list", backlog.Iterations)
	}
}

func TestEachIterationOfTheBacklogHoldsItsPendingAndInProgressStoriesAndSpikesInOneOrderEachWithItsType(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	withPoints := func(points any) map[string]any {
		return map[string]any{"acceptance_criteria": []any{"It works."}, "points": points, "theme": "Storage"}
	}
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Pending", Document: withPoints(float64(3))})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Started", Document: withPoints(float64(21))})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike pending", Document: timeBoxed()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S2", Title: "Spike done", Document: timeBoxed()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Done", Document: withPoints(float64(1))})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "4", Title: "Discarded", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Unestimated", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "5", Title: "Taken", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S3", Title: "Spike taken", Document: map[string]any{
		"uncertainties": []any{"Does it scale?"}, "time_box": "30min",
	}})
	changeStatus(t, workspace, core.StatusChange{Label: "S3", Status: "in_progress", By: "agent 9"})
	changeStatus(t, workspace, core.StatusChange{Label: "S2", Status: "done", Discovery: "It works."})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Label: "5", Status: "in_progress", By: "agent 7"})
	changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "done", By: "agent 8"})
	changeStatus(t, workspace, core.StatusChange{Label: "4", Status: "discarded", Reason: "Obsolete"})

	backlog := readBacklog(t, workspace, "")

	want := []core.BacklogItem{
		{Type: "story", Label: "1", Title: "Pending", Status: "pending", Points: float64(3)},
		{Type: "story", Label: "2", Title: "Started", Status: "in_progress", Points: float64(21)},
		{Type: "spike", Label: "S1", Title: "Spike pending", Status: "pending", TimeBox: "2h"},
		{Type: "story", Label: "14a", Title: "Unestimated", Status: "pending"},
		{Type: "story", Label: "5", Title: "Taken", Status: "in_progress", StartedBy: "agent 7"},
		{Type: "spike", Label: "S3", Title: "Spike taken", Status: "in_progress", TimeBox: "30min", StartedBy: "agent 9"},
	}
	if len(backlog.Iterations) != 1 || !reflect.DeepEqual(backlog.Iterations[0].Items, want) {
		t.Errorf("backlog = %+v, want one iteration with the items %+v", backlog, want)
	}
}

func TestEachIterationOfTheBacklogCountsItsDoneAndDiscardedStoriesAndSpikesTogether(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	for _, label := range []string{"1", "2", "3", "4"} {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Story " + label, Document: criteria()})
	}
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Label: "3", Status: "discarded", Reason: "Obsolete"})
	for _, label := range []string{"S1", "S2", "S3"} {
		createSpike(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Spike " + label, Document: timeBoxed()})
	}
	changeStatus(t, workspace, core.StatusChange{Label: "S1", Status: "done", Discovery: "It works."})
	changeStatus(t, workspace, core.StatusChange{Label: "S2", Status: "discarded", Reason: "Obsolete"})

	backlog := readBacklog(t, workspace, "")

	counts := map[string][2]int{}
	for _, iteration := range backlog.Iterations {
		counts[iteration.Label] = [2]int{iteration.DoneItems, iteration.DiscardedItems}
	}
	if want := map[string][2]int{"1": {3, 2}, "2": {0, 0}}; !reflect.DeepEqual(counts, want) {
		t.Errorf("done and discarded items per iteration = %v, want %v", counts, want)
	}
}

func readBacklog(t *testing.T, workspace core.Workspace, project string) core.Backlog {
	t.Helper()
	backlog, err := workspace.ReadBacklog(project)
	if err != nil {
		t.Fatalf("ReadBacklog() error = %v", err)
	}
	return backlog
}
