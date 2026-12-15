package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheTypeOfAStoryOrASpikeMayComeBeforeItsLabelAndIsCheckedAgainstTheRecord(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "2", "Story two")

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"show", "story", "1"}, "Story 1: Story one\n", "", 0},
		{[]string{"show", "story", "--output", "yaml", "1"}, "label: '1'\n", "", 0},
		{[]string{"show", "spike", "1"}, "", `xp show: "1" is a story, not a spike` + "\n", 1},
		{[]string{"edit", "spike", "--title", "Spike one, edited", "S1"}, "Spike S1: Spike one, edited\n", "", 0},
		{[]string{"edit", "story", "--title", "Renamed", "S1"}, "", `xp edit: "S1" is a spike, not a story` + "\n", 1},
		{[]string{"move", "story", "--before", "1", "2"}, `Story "2" is now before "1" in iteration "1".` + "\n", "", 0},
		{[]string{"move", "spike", "2"}, "", `xp move: "2" is a story, not a spike` + "\n", 1},
		{[]string{"status", "story", "1", "in_progress"}, `Story "1" of iteration "1" is now in_progress.` + "\n", "", 0},
		{[]string{"status", "spike", "1", "done"}, "", `xp status: "1" is a story, not a spike` + "\n", 1},
		{[]string{"delete", "spike", "2"}, "", `xp delete: "2" is a story, not a spike` + "\n", 1},
		{[]string{"delete", "story", "2"}, `Story "2" of iteration "1" is now deleted; it was pending.` + "\n", "", 0},
		{[]string{"show", "story", "--deleted", "2"}, "Story 2: Story two\n", "", 0},
		{[]string{"recover", "spike", "2", "pending"}, "", `xp recover: "2" is a story, not a spike` + "\n", 1},
		{[]string{"recover", "story", "2", "pending"}, `Story "2" of iteration "1" is back, pending.` + "\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || stderr != run.stderr || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

func TestALabelEqualToATypeWordStillNamesItsItemAlone(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "story", "Named story")
	runXP(t, checkout, "create", "spike", "--iteration", "1", "--uncertainty", "Why?", "--time-box", "1h", "iteration", "Named iteration")

	for _, run := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"show", "story"}, "Story story: Named story\n"},
		{[]string{"show", "story", "story"}, "Story story: Named story\n"},
		{[]string{"show", "iteration"}, "Spike iteration: Named iteration\n"},
		{[]string{"show", "spike", "iteration"}, "Spike iteration: Named iteration\n"},
		{[]string{"status", "story", "in_progress"}, `Story "story" of iteration "1" is now in_progress.` + "\n"},
		{[]string{"status", "story", "story", "pending"}, `Story "story" of iteration "1" is now pending.` + "\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.HasPrefix(stdout, run.stdout) || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.stdout)
		}
	}
}

func TestTheTypeOfAnIterationMayComeAfterTheFlagsAsTheTypeOfAStoryOrASpikeMay(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "iteration", "2", "Second")

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"show", "--output", "yaml", "iteration", "1"}, "title: First\n", "", 0},
		{[]string{"show", "--deleted", "iteration", "1"}, "", "xp show: flag provided but not defined: -deleted\n", 2},
		{[]string{"close", "--project", "feature-a", "iteration", "2"}, `Iteration "2" is now closed, finished.` + "\n", "", 0},
		{[]string{"close", "--project", "feature-a", "2"}, "", `xp close: name the type of what to close, as in "close iteration <label>"` + "\n", 2},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || !strings.HasPrefix(stderr, run.stderr) ||
			(run.stderr == "") != (stderr == "") || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}
