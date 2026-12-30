package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestShowIterationAndTheBacklogSayThePointsOfTheIterationAndWhatHasNoEstimate(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Unestimated")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "--points", "5", "Estimated")
	mustRun(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "4", "done")

	shown := mustRun(t, checkout, "show", "iteration", "1")
	backlog := mustRun(t, checkout, "backlog")

	if want := "\n- **Points:** 5 of 7 done, 1 item without estimate\n"; !strings.Contains(shown, want) {
		t.Errorf("xp show iteration 1 printed\n%s\nwant it to say %q", shown, want)
	}
	if want := "\n1 of 4 done, 5 of 7 points done, 1 item without estimate\n"; !strings.Contains(backlog, want) {
		t.Errorf("xp backlog printed\n%s\nwant it to say %q", backlog, want)
	}
}

func TestEditTakesTheEstimateAway(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "--points", "5", "Estimated")

	cleared := mustRun(t, checkout, "edit", "--points", "", "2")

	if shown := mustRun(t, checkout, "show", "2"); strings.Contains(cleared+shown, "**Points:**") {
		t.Errorf("xp edit --points \"\" printed\n%s\nand xp show\n%s\nwant no points", cleared, shown)
	}
	for _, args := range [][]string{{"edit", "--points", " ", "2"}, {"create", "story", "--points", "", "Story"}} {
		if _, stderr, status := runXP(t, checkout, args...); !strings.Contains(stderr, "use one of 1, 2, 3, 5, 8, 13 or 21") || status != 2 {
			t.Errorf("xp %q: error output %q, exit status %d; want the scale and 2", args, stderr, status)
		}
	}
}
