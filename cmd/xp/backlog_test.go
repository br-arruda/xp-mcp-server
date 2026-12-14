package main

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheBacklogPrintsEachOpenIterationWithItsOpenStoriesAsAnAlignedTableAndTheCountOfTheClosedOnes(t *testing.T) {
	backlog := core.Backlog{Iterations: []core.BacklogIteration{
		{Label: "1", Title: "Walking skeleton", DoneStories: 2, DiscardedStories: 1, Stories: []core.BacklogStory{
			{Label: "7", Title: "Command line", Status: "in_progress", Points: float64(2)},
			{Label: "14a", Title: "Spike on worktrees", Status: "pending", Points: "Spike 2h"},
			{Label: "8", Title: "Unestimated", Status: "pending"},
			{Label: "9", Title: "Half a point", Status: "pending", Points: 0.5},
		}},
		{Label: "2", Title: "Nothing open", Stories: []core.BacklogStory{}},
	}}
	var out strings.Builder

	if err := writeBacklog(&out, backlog); err != nil {
		t.Fatal(err)
	}

	want := `Iteration 1: Walking skeleton
  LABEL  STATUS       POINTS    TITLE
  7      in_progress  2         Command line
  14a    pending      Spike 2h  Spike on worktrees
  8      pending      -         Unestimated
  9      pending      0.5       Half a point
  2 done, 1 discarded

Iteration 2: Nothing open
  0 done, 0 discarded
`
	if out.String() != want {
		t.Errorf("writeBacklog() printed\n%s\nwant\n%s", out.String(), want)
	}
}

func TestABacklogWithoutOpenIterationsPrintsALineSayingSo(t *testing.T) {
	var out strings.Builder

	if err := writeBacklog(&out, core.Backlog{Iterations: []core.BacklogIteration{}}); err != nil {
		t.Fatal(err)
	}

	if want := "There is no open iteration in this project.\n"; out.String() != want {
		t.Errorf("writeBacklog() printed %q, want %q", out.String(), want)
	}
}
