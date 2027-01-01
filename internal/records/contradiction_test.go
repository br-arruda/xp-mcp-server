package records_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWhatContradictsInFilesThatCanBeReadIsToldApartFromTheProblemsOfReading(t *testing.T) {
	item := func(status, more string) string {
		return "---\niteration: 6\nstatus: " + status + "\n" + more + "---\n# a\n## Acceptance criteria\nOne\n"
	}
	open, closed := "---\nstatus: open\n---\n# a\n", "---\nstatus: closed\nending: finished\n---\n# a\n"
	ended := strings.Replace(closed, "finished", "ended\nreason: b", 1)
	date := "closed_at: 2026-12-02\n"
	noDate := `has no date in the field "closed_at"`
	for name, c := range map[string]struct {
		iteration, story string
		want             []string
	}{
		"a pending item in a closed iteration":           {closed, item("pending", ""), []string{"is pending, but iteration 6 is closed"}},
		"an item in progress in a closed iteration":      {closed, item("in_progress", ""), []string{"is in_progress, but iteration 6 is closed"}},
		"a done item in a closed iteration":              {closed, item("done", date), nil},
		"a discarded item in a finished iteration":       {closed, item("discarded", date+"discard_reason: b\n"), []string{"is discarded, but iteration 6 ended as finished"}},
		"a discarded item in an iteration that ended":    {ended, item("discarded", date+"discard_reason: b\n"), nil},
		"a discarded item in an open iteration":          {open, item("discarded", date+"discard_reason: b\n"), nil},
		"a deleted item that was discarded":              {closed, item("deleted", "status_before_deletion: discarded\ndeleted_at: 2026-12-02\n"), nil},
		"a deleted item in a closed iteration":           {closed, item("deleted", "status_before_deletion: pending\ndeleted_at: 2026-12-02\n"), nil},
		"a pending item in an open iteration":            {open, item("pending", ""), nil},
		"a done item with no date":                       {open, item("done", ""), []string{noDate}},
		"a done item with no date in a closed iteration": {closed, item("done", ""), []string{noDate}},
	} {
		t.Run(name, func(t *testing.T) {
			tree := sampleTree()
			tree[iterationPath] = &fstest.MapFile{Data: []byte(c.iteration)}
			tree[storyPath] = &fstest.MapFile{Data: []byte(c.story)}

			project := read(t, tree)

			checkProblems(t, project, nil)
			project.Problems = slices.Clone(project.Contradictions)
			var want []expected
			for _, says := range c.want {
				want = append(want, expected{storyPath, 0, says})
			}
			checkProblems(t, project, want)
		})
	}
}

func TestADateThatIsNotAcceptedIsOneProblemAndNotAlsoADateThatIsMissing(t *testing.T) {
	for _, date := range []string{"yesterday", "[2026-12-02]"} {
		tree := sampleTree()
		tree[storyPath].Data = []byte("---\nstatus: done\niteration: 6\nclosed_at: " + date + "\n---\n# a\n## Acceptance criteria\nOne\n")

		project := read(t, tree)

		project.Problems = project.ToCorrect()
		checkProblems(t, project, []expected{{storyPath, 4, `the field "closed_at"`}})
	}
}
