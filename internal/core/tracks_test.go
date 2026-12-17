package core_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheTracksOfAnIterationSayWhatGoesInSequenceAndWhatInParallel(t *testing.T) {
	for name, c := range map[string]struct{ stories, want []string }{
		"a sequence and two before one":    {[]string{"", "high 1", "", "", " 3 4"}, []string{"1 > 2", "3, 4 > 5"}},
		"what is apart on one line":        {[]string{"", " 1", "", "high"}, []string{"1 > 2", "4, 3"}},
		"one before two, that meet again":  {[]string{"", " 1", " 1", " 2 3"}, []string{"1 > 2, 3 > 4"}},
		"two roots before one":             {[]string{"", "", " 1 2"}, []string{"1, 2 > 3"}},
		"two sequences that meet":          {[]string{"", " 1", "", " 2 3"}, []string{"1 > 2", "3, 2 > 4"}},
		"one needs only part of a step":    {[]string{"", "", " 1", " 3 2", " 2"}, []string{"1 > 3", "2, 3 > 4", "2 > 5"}},
		"what another already waits for":   {[]string{"", " 1", " 1 2"}, []string{"1 > 2 > 3"}},
		"what is of another iteration":     {[]string{" 40", " 41"}, []string{"1, 2"}},
		"a circle, with one that waits it": {[]string{" 2", " 3", " 1", " 3"}, []string{"1 > 3 > 2 > 4"}},
		"nothing":                          {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			createStories(t, workspace, "1", c.stories...)

			whole, err := workspace.ReadIteration("", "1", "")

			if err != nil || !reflect.DeepEqual(whole.Tracks, c.want) {
				t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, c.want)
			}
		})
	}
}

func TestTheTracksFollowWhatIsWaitedForThroughOtherIterationsWithoutItsItems(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", " 4", " 5", "")
	createStories(t, workspace, "2", " 6", " 1")
	check := func(want ...string) {
		t.Helper()
		if whole, err := workspace.ReadIteration("", "1", ""); err != nil || !reflect.DeepEqual(whole.Tracks, want) {
			t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, want)
		}
	}

	check("4 > 2", "1 > 3")

	changeStatus(t, workspace, core.StatusChange{Number: "6", Status: "done"})
	check("4 > 2", "1, 3")
}

const mostStories = 12

// waiting tells, of two stories by their numbers, whether the first waits for the second.
type waiting [mostStories + 1][mostStories + 1]bool

func (w *waiting) follow() {
	for through := range w {
		for a := range w {
			for b := range w {
				w[a][b] = w[a][b] || w[a][through] && w[through][b]
			}
		}
	}
}

// The drawing is read as its legend says, and compared with who waits for whom found in another way.
func TestTheTracksSayOfEachTwoItemsWhetherOneWaitsForTheOtherAndNothingElse(t *testing.T) {
	workspace := newProject(t)
	random := rand.New(rand.NewPCG(84, 5))
	for round := range 60 {
		wanted, here := storiesAtRandom(t, random)

		whole, err := workspace.ReadIteration("", "1", "")

		if err != nil {
			t.Fatal(err)
		}
		drawn, shown := readTracks(t, whole.Tracks)
		for a := range wanted {
			for b := range wanted {
				wanted[a][b] = wanted[a][b] && here[a] && here[b]
			}
		}
		if shown != here || drawn != wanted {
			t.Fatalf("round %d: the tracks are %q, and the items %+v", round, whole.Tracks, whole.Items)
		}
	}
}

// It writes each story in one of two iterations, and answers which are in the first one.
func storiesAtRandom(t *testing.T, random *rand.Rand) (wanted waiting, here [mostStories + 1]bool) {
	t.Helper()
	for n := 1; n <= mostStories; n++ {
		var needs []string
		for needed := 1; needed < n; needed++ {
			if random.IntN(4) == 0 {
				needs, wanted[n][needed] = append(needs, strconv.Itoa(needed)), true
			}
		}
		here[n] = random.IntN(4) > 0
		place, other := fmt.Sprintf("sample/it01/S%03d.md", n), fmt.Sprintf("sample/it02/S%03d.md", n)
		if !here[n] {
			place, other = other, place
		}
		if err := os.RemoveAll(pathOf(other)); err != nil {
			t.Fatal(err)
		}
		writeByHand(t, place, "---\ntitle: a\nstatus: pending\ndepends_on: ["+strings.Join(needs, ", ")+"]\n---\n\n## Acceptance criteria\n\na\n")
	}
	wanted.follow()
	return wanted, here
}

func readTracks(t *testing.T, tracks []string) (drawn waiting, shown [mostStories + 1]bool) {
	t.Helper()
	for _, line := range tracks {
		var before []int
		for step := range strings.SplitSeq(line, " > ") {
			var now []int
			for text := range strings.SplitSeq(step, ", ") {
				n, err := strconv.Atoi(text)
				if err != nil {
					t.Fatal(err)
				}
				now, shown[n] = append(now, n), true
				for _, needed := range before {
					drawn[n][needed] = true
				}
			}
			before = now
		}
	}
	drawn.follow()
	return drawn, shown
}

func TestANumberOfTwoFilesIsOnceInTheTracks(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "high", " 2")
	writeByHand(t, "sample/it01/K002/README.md", "---\ntitle: a\nstatus: pending\ntime_box: 2h\ndepends_on: [1]\n---\n\n## Uncertainties\n\na\n")

	whole, err := workspace.ReadIteration("", "1", "")

	if want := []string{"1 > 2 > 3"}; err != nil || !reflect.DeepEqual(whole.Tracks, want) || len(whole.Items) != 4 {
		t.Errorf("iteration = %+v (%v), want the tracks %q and all the items", whole, err, want)
	}
}

func TestWhatIsClosedIsInNoTrack(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", " 1", " 2", " 3")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	deleteItem(t, workspace, "4")

	whole, err := workspace.ReadIteration("", "1", "")

	if want := []string{"2 > 3"}; err != nil || !reflect.DeepEqual(whole.Tracks, want) {
		t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, want)
	}
}
