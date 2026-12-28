package core_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const refineFirst = `still needs refinement, so refine it first, and then take the mark away with xp edit --needs-refinement=false 1, or change_item with "needs_refinement" false`

func createToRefine(t *testing.T, create func(core.NewItem) (core.Item, error), item core.NewItem) core.Item {
	t.Helper()
	item.NeedsRefinement = true
	created, err := create(item)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestAnItemThatNeedsRefinementNeedsOnlyATitleWhereverItIs(t *testing.T) {
	workspace := newProject(t)
	for itemType, create := range map[string]func(core.NewItem) (core.Item, error){
		"story": workspace.CreateStory, "spike": workspace.CreateSpike, "bug": workspace.CreateBug,
	} {
		for _, iteration := range []string{"1", "backlog"} {
			created := createToRefine(t, create, core.NewItem{Title: "a", Iteration: iteration})

			if !created.NeedsRefinement || created.Title != "a" || created.Type != itemType || len(created.Problems) > 0 {
				t.Errorf("a %s created in %q = %+v, want it with the mark", itemType, iteration, created)
			}
		}
	}
	if got := modelHere(t); !strings.HasPrefix(got, "5\n") {
		t.Errorf("the model = %q, want 5", got)
	}
}

func TestAnItemThatNeedsRefinementNeitherStartsNorIsDone(t *testing.T) {
	for _, iteration := range []string{"1", "backlog"} {
		workspace := newProject(t)
		version := createToRefine(t, workspace.CreateStory, core.NewItem{Title: "a", Iteration: iteration, AcceptanceCriteria: "- [x] b"}).Version
		for _, status := range []string{"in_progress", "done"} {
			checkRefused(t, "ChangeItemStatus()", errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: status, Result: "c", Decisions: "none"})),
				"story 1 "+refineFirst)
		}
		deleteItem(t, workspace, "1")
		if _, err := workspace.RecoverItem(core.ItemRecovery{Number: "1", Status: "pending"}); err != nil {
			t.Error(err)
		}
		discarded := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "2 and 3 took its place"})
		if discarded.Status != "discarded" || discarded.NeedsRefinement || len(discarded.Problems) > 0 {
			t.Errorf("discarded = %+v, want nothing left to refine", discarded)
		}
	}
}

func TestARefinedItemIsTheSameOneAndTheMarkGoesAwayWithWhatTheIterationAsks(t *testing.T) {
	workspace := newProject(t)
	created := createToRefine(t, workspace.CreateStory, core.NewItem{Title: "a", Iteration: "1"})

	checkRefused(t, "ChangeItem()", errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: created.Version, Fields: map[string]any{"needs_refinement": false}})),
		`the section "## Acceptance criteria" is missing`)
	refined, err := changeFields(workspace, t, "1", map[string]any{"needs_refinement": false, "acceptance_criteria": "- It works."})
	if err != nil || refined.Number != 1 || refined.NeedsRefinement || refined.AcceptanceCriteria != "- [ ] It works." {
		t.Fatalf("ChangeItem() = %+v, %v, want the same item with no mark", refined, err)
	}
	if log := lastCommits(t, "1"); log != "sample it01: S001 acceptance criteria, needs refinement changed\n" {
		t.Errorf("log = %q", log)
	}
	if again, err := changeFields(workspace, t, "1", map[string]any{"needs_refinement": true, "acceptance_criteria": ""}); err != nil || !again.NeedsRefinement || again.AcceptanceCriteria != "" {
		t.Errorf("ChangeItem() = %+v, %v, want it to refine again", again, err)
	}
}

func TestTheMarkOfTheRefinementIsWrittenInAnEditorToo(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	save := func(old, replacement string) (core.Item, error) {
		read, err := workspace.ReadItemFile(core.ItemName{Number: "1"})
		if err != nil {
			t.Fatal(err)
		}
		return workspace.ChangeItemFile(core.FileChange{Number: "1", Read: read.Content, Content: strings.Replace(read.Content, old, replacement, 1)})
	}

	if marked, err := save("title: a\n", "title: a\nneeds_refinement: true\n"); err != nil || !marked.NeedsRefinement {
		t.Errorf("ChangeItemFile() = %+v, %v, want it to refine", marked, err)
	}
	if refined, err := save("needs_refinement: true\n", ""); err != nil || refined.NeedsRefinement {
		t.Errorf("ChangeItemFile() = %+v, %v, want it refined", refined, err)
	}
}

func TestTheNextItemMayBeOneToRefineAndTheBacklogSaysSo(t *testing.T) {
	workspace := newProject(t)
	createToRefine(t, workspace.CreateStory, core.NewItem{Title: "a", Iteration: "1", Priority: "high"})
	createStory(t, workspace, "1", "b")

	backlog := readBacklog(t, workspace)
	if backlog.Next != 1 || !backlog.NextIsRefinement || !backlog.Iterations[0].Ready[0].NeedsRefinement || backlog.Iterations[0].Ready[0].Title != "a" {
		t.Errorf("backlog = %+v, want the refinement of 1 next", backlog)
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "c"})
	backlog = readBacklog(t, workspace)
	if answer, err := json.Marshal(backlog); err != nil || backlog.Next != 2 || strings.Contains(string(answer), "refinement") {
		t.Errorf("the backlog is %s (%v), want 2 next and nothing to refine", answer, err)
	}
}

func TestTheMarkIsBeforeTheTitleOnlyInWords(t *testing.T) {
	for title, want := range map[string]string{"a": "[Refine] a", "[Refine] a": "[Refine] a", "[refine] a": "[refine] a"} {
		if got := core.TitleInWords(title, true); got != want {
			t.Errorf("TitleInWords(%q) = %q, want %q", title, got, want)
		}
		if got := core.TitleInWords(title, false); got != title {
			t.Errorf("TitleInWords(%q) = %q, want it as it is", title, got)
		}
	}
}

func TestWhatNeedsRefinementIsNamedAndFoundByItsMark(t *testing.T) {
	workspace := newProject(t)
	if _, err := workspace.CreateStory(core.NewItem{Title: "a", Iteration: "1", AcceptanceCriteria: "- d"}); err != nil {
		t.Fatal(err)
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	if _, err := changeFields(workspace, t, "1", map[string]any{"needs_refinement": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateBug(core.NewItem{Title: "b", Iteration: "1", Evidence: "c"}); err != nil {
		t.Fatal(err)
	}

	found, err := workspace.SearchItems("[refine]", core.ItemFilter{})
	if err != nil || len(found.Items) != 1 || found.Items[0].Title != "a" || !found.Items[0].NeedsRefinement || found.Items[0].Line != "[Refine] a" {
		t.Errorf("SearchItems() = %+v, %v, want the one to refine, with its title as it is", found, err)
	}
	left, err := workspace.ReadCriteriaLeft(core.CriteriaFilter{Item: "1"})
	if err != nil || len(left.Items) != 1 || !left.Items[0].NeedsRefinement {
		t.Errorf("ReadCriteriaLeft() = %+v, %v, want the mark", left, err)
	}
	if started := changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"}); !strings.Contains(started.ToResume, fmt.Sprintf("story 1, %q", "[Refine] a")) {
		t.Errorf("to_resume = %q, want the mark before the title", started.ToResume)
	}
}
