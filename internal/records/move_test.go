package records_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestAnItemMovesToAnotherIterationByItsPathAlone(t *testing.T) {
	tree := sampleTree()
	tree["sample/it07/iteration.md"] = &fstest.MapFile{Data: []byte(iterationFile)}
	project := read(t, tree)
	for n, want := range []records.Move{
		{From: "sample/it06/S066.md", To: "sample/it07/S066.md"},
		{From: "sample/it06/K074", To: "sample/it07/K074"},
	} {
		move, err := project.MoveItem(project.Iterations[0].Items[n], 7)

		if err != nil || move != want {
			t.Errorf("MoveItem() = %+v, %v, want %+v", move, err, want)
		}
	}
}

func TestAMoveThatCannotBeMadeIsRefused(t *testing.T) {
	tree := sampleTree()
	tree["sample/it07/iteration.md"] = &fstest.MapFile{Data: []byte(iterationFile)}
	tree["sample/it07/S066.md"] = &fstest.MapFile{Data: []byte(storyFile)}
	project := read(t, tree)
	for iteration, says := range map[int]string{
		6: "S066.md is already in iteration 6", 7: "sample/it07/S066.md already exists", 9: "iteration 9 does not exist",
	} {
		_, err := project.MoveItem(project.Iterations[0].Items[0], iteration)

		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("MoveItem() to %d: error = %v, want one with %q", iteration, err, says)
		}
	}
}
