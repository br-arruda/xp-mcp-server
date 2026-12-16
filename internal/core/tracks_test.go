package core_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheTracksOfAnIterationSayWhatGoesInSequenceAndWhatInParallel(t *testing.T) {
	for name, c := range map[string]struct{ stories, want []string }{
		"a sequence and two before one":    {[]string{"", "high 1", "", "", " 3 4"}, []string{"1 > 2", "3, 4 > 5"}},
		"what is apart on one line":        {[]string{"", " 1", "", "high"}, []string{"1 > 2", "4, 3"}},
		"one before two, that meet again":  {[]string{"", " 1", " 1", " 2 3"}, []string{"1 > 2, 3 > 4"}},
		"two sequences that meet":          {[]string{"", " 1", "", " 2 3"}, []string{"1, 3 > 2 > 4"}},
		"what is of another iteration":     {[]string{" 40", " 41"}, []string{"1, 2"}},
		"a circle, with one that waits it": {[]string{" 2", " 3", " 1", " 3"}, []string{"1 > 3 > 2, 4"}},
		"nothing":                          {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			createStories(t, workspace, "1", c.stories...)

			whole, err := workspace.ReadIteration("", "1")

			if err != nil || !reflect.DeepEqual(whole.Tracks, c.want) {
				t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, c.want)
			}
		})
	}
}

func TestANumberOfTwoFilesIsOnceInTheTracks(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "high", " 2")
	writeByHand(t, "sample/it01/K002/README.md", "---\ntitle: a\nstatus: pending\ntime_box: 2h\ndepends_on: [1]\n---\n\n## Uncertainties\n\na\n")

	whole, err := workspace.ReadIteration("", "1")

	if want := []string{"2 > 3", "1"}; err != nil || !reflect.DeepEqual(whole.Tracks, want) || len(whole.Items) != 4 {
		t.Errorf("iteration = %+v (%v), want the tracks %q and all the items", whole, err, want)
	}
}

func TestWhatIsClosedIsInNoTrack(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", " 1", " 2", " 3")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	deleteItem(t, workspace, "4")

	whole, err := workspace.ReadIteration("", "1")

	if want := []string{"2 > 3"}; err != nil || !reflect.DeepEqual(whole.Tracks, want) {
		t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, want)
	}
}
