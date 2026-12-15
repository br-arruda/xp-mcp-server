package main

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheBacklogNamesItsProjectAndPrintsEachOpenIterationWithItsOpenItemsAsAnAlignedTableAndTheCountsOfTheClosedOnes(t *testing.T) {
	backlog := core.Backlog{Project: "feature-a", ClosedIterations: 3, Iterations: []core.BacklogIteration{
		{Label: "1", Title: "Walking skeleton", DoneItems: 2, DiscardedItems: 1, Items: []core.BacklogItem{
			{Type: "story", Label: "7", Title: "Command line", Status: "in_progress", Points: float64(2)},
			{Type: "spike", Label: "14a", Title: "Worktrees", Status: "pending", TimeBox: "2h"},
			{Type: "story", Label: "8", Title: "Unestimated", Status: "pending"},
			{Type: "story", Label: "9", Title: "Half a point", Status: "pending", Points: 0.5},
		}},
		{Label: "2", Title: "Nothing open", Items: []core.BacklogItem{}},
	}}
	var out strings.Builder

	if err := writeBacklog(&out, backlog); err != nil {
		t.Fatal(err)
	}

	want := `Project feature-a

Iteration 1: Walking skeleton
  LABEL  TYPE   STATUS       ESTIMATE  TITLE
  7      story  in_progress  2         Command line
  14a    spike  pending      2h        Worktrees
  8      story  pending      -         Unestimated
  9      story  pending      0.5       Half a point
  2 done, 1 discarded

Iteration 2: Nothing open
  0 done, 0 discarded

Closed iterations: 3
`
	if out.String() != want {
		t.Errorf("writeBacklog() printed\n%s\nwant\n%s", out.String(), want)
	}
}

func TestABacklogWithoutOpenIterationsNamesItsProjectAndPrintsALineSayingSo(t *testing.T) {
	var out strings.Builder

	if err := writeBacklog(&out, core.Backlog{Project: "feature-a", Iterations: []core.BacklogIteration{}, ClosedIterations: 1}); err != nil {
		t.Fatal(err)
	}

	if want := "Project feature-a\n\nThere is no open iteration in this project.\nClosed iterations: 1\n"; out.String() != want {
		t.Errorf("writeBacklog() printed %q, want %q", out.String(), want)
	}
}
