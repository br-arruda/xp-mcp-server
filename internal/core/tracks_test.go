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

			whole, err := workspace.ReadIteration("", "1")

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
		if whole, err := workspace.ReadIteration("", "1"); err != nil || !reflect.DeepEqual(whole.Tracks, want) {
			t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, want)
		}
	}

	check("4 > 2", "1 > 3")

	changeStatus(t, workspace, core.StatusChange{Number: "6", Status: "done"})
	check("4 > 2", "1, 3")
}

// The drawing is read as its legend says, and compared with who waits for whom found in another way.
func TestTheTracksSayOfEachTwoItemsWhetherOneWaitsForTheOtherAndNothingElse(t *testing.T) {
	workspace := newProject(t)
	random := rand.New(rand.NewPCG(84, 5))
	for round := range 60 {
		const most = 12
		waits := [most + 1][most + 1]bool{}
		here := map[int]bool{}
		written := ""
		for n := 1; n <= most; n++ {
			var needs []string
			for needed := 1; needed < n; needed++ {
				if random.IntN(4) == 0 {
					needs, waits[n][needed] = append(needs, strconv.Itoa(needed)), true
				}
			}
			folders := []string{"it01", "it02"}
			folder := 0
			if random.IntN(4) == 0 {
				folder = 1
			}
			here[n] = folder == 0
			file := fmt.Sprintf("S%03d.md", n)
			if err := os.RemoveAll(pathOf("sample/" + folders[1-folder] + "/" + file)); err != nil {
				t.Fatal(err)
			}
			content := "---\ntitle: a\nstatus: pending\ndepends_on: [" + strings.Join(needs, ", ") + "]\n---\n\n## Acceptance criteria\n\na\n"
			writeByHand(t, "sample/"+folders[folder]+"/"+file, content)
			written += fmt.Sprintln(folders[folder], n, needs)
		}
		follow(&waits)

		whole, err := workspace.ReadIteration("", "1")

		if err != nil {
			t.Fatal(err)
		}
		drawn, shown := [most + 1][most + 1]bool{}, map[int]bool{}
		for _, line := range whole.Tracks {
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
		follow(&drawn)
		for a := 1; a <= most; a++ {
			if shown[a] != here[a] {
				t.Fatalf("round %d: %d is drawn: %v, in the iteration: %v\n%s%q", round, a, shown[a], here[a], written, whole.Tracks)
			}
			for b := 1; b <= most; b++ {
				if here[a] && here[b] && waits[a][b] != drawn[a][b] {
					t.Fatalf("round %d: %d waits for %d: %v, and the tracks say %v\n%s%q", round, a, b, waits[a][b], drawn[a][b], written, whole.Tracks)
				}
			}
		}
	}
}

func follow(waits *[13][13]bool) {
	for through := range waits {
		for a := range waits {
			for b := range waits {
				waits[a][b] = waits[a][b] || waits[a][through] && waits[through][b]
			}
		}
	}
}

func TestANumberOfTwoFilesIsOnceInTheTracks(t *testing.T) {
	workspace := newProject(t)
	createStories(t, workspace, "1", "", "high", " 2")
	writeByHand(t, "sample/it01/K002/README.md", "---\ntitle: a\nstatus: pending\ntime_box: 2h\ndepends_on: [1]\n---\n\n## Uncertainties\n\na\n")

	whole, err := workspace.ReadIteration("", "1")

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

	whole, err := workspace.ReadIteration("", "1")

	if want := []string{"2 > 3"}; err != nil || !reflect.DeepEqual(whole.Tracks, want) {
		t.Errorf("tracks = %q (%v), want %q", whole.Tracks, err, want)
	}
}
