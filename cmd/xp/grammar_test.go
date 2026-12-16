package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheTypeOfAStoryOrASpikeMayComeBeforeItsLabelAndIsCheckedAgainstTheRecord(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "It works.", "Story two")
	runXP(t, checkout, "create", "iteration", "Second")

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"show", "story", "1"}, "Story 1: Story one\n", "", 0},
		{[]string{"show", "story", "--output", "yaml", "1"}, "number: 1\n", "", 0},
		{[]string{"show", "spike", "1"}, "", `xp show: 1 is a story, not a spike` + "\n", 1},
		{[]string{"edit", "spike", "--title", "Spike one, edited", "2"}, "Spike 2: Spike one, edited\n", "", 0},
		{[]string{"edit", "story", "--title", "Renamed", "2"}, "", `xp edit: 2 is a spike, not a story` + "\n", 1},
		{[]string{"move", "story", "--iteration", "2", "3"}, `Story 3 is now in iteration 2.` + "\n", "", 0},
		{[]string{"move", "spike", "3"}, "", `xp move: 3 is a story, not a spike` + "\n", 1},
		{[]string{"status", "story", "1", "in_progress"}, `Story 1 of iteration 1 is now in_progress.` + "\n", "", 0},
		{[]string{"status", "spike", "1", "done"}, "", `xp status: 1 is a story, not a spike` + "\n", 1},
		{[]string{"delete", "spike", "3"}, "", `xp delete: 3 is a story, not a spike` + "\n", 1},
		{[]string{"delete", "story", "3"}, `Story 3 of iteration 2 is now deleted; it was pending.` + "\n", "", 0},
		{[]string{"show", "story", "--deleted", "3"}, "Story 3: Story two\n", "", 0},
		{[]string{"recover", "spike", "3", "pending"}, "", `xp recover: 3 is a story, not a spike` + "\n", 1},
		{[]string{"recover", "story", "3", "pending"}, `Story 3 of iteration 2 is back, pending.` + "\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || stderr != run.stderr || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

func TestALabelThatIsAWordOfTheCommandLineIsRefusedAtCreationAndTheHelpSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	stdout, stderr, status := runXP(t, checkout, "create", "project", "list")

	want := `xp create: the project label "list" is a word of the command line; a label cannot be any of: mcp, backlog, list, `
	if stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
		t.Errorf("xp create project list: printed %q, error output %q, exit status %d; want nothing, %q... and 1", stdout, stderr, status, want)
	}
	if listed := mustRun(t, checkout, "list", "projects"); listed != "There is no project in this repository.\n" {
		t.Errorf("xp list projects printed %q, want none", listed)
	}
	if help := mustRun(t, checkout, "create", "project", "--help"); !strings.Contains(help, "A label cannot be a word of the command line") {
		t.Errorf("xp create project --help printed %q, want it to say which labels are refused", help)
	}
}

func TestATypeWordIsAlwaysATypeSoATypeWithoutItsLabelIsAWrongUse(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for _, run := range []struct {
		args   []string
		stderr string
	}{
		{[]string{"show", "story"}, "xp show: needs <number>\n"},
		{[]string{"show", "--project", "feature-a", "spike"}, "xp show: needs <number>\n"},
		{[]string{"show", "iteration"}, "xp show: needs <number>\n"},
		{[]string{"show", "text"}, "xp show: needs <number>\n"},
		{[]string{"show", "text", "iteration"}, "xp show: needs <number>\n"},
		{[]string{"edit", "text", "--from", "-", "story"}, "xp edit: needs <number>\n"},
		{[]string{"status", "story", "in_progress"}, "xp status: needs <number> <status>\n"},
		{[]string{"recover", "--project", "feature-a", "spike", "pending"}, "xp recover: needs <number> <status>\n"},
		{[]string{"close", "iteration"}, "xp close: needs <number>\n"},
		{[]string{"edit", "iteration"}, "xp edit: needs <number>\n"},
		{[]string{"edit", "--project", "feature-a", "iteration"}, "xp edit: needs <number>\n"},
		{[]string{"edit", "project", "feature-a"}, "xp edit: unexpected argument feature-a\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != "" || !strings.HasPrefix(stderr, run.stderr+"usage: xp <verb>") || status != 2 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2",
				run.args, stdout, stderr, status, run.stderr)
		}
	}
}

func TestTheTypeOfAnIterationMayComeAfterTheFlagsAsTheTypeOfAStoryOrASpikeMay(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "iteration", "Second")

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"show", "--output", "yaml", "iteration", "1"}, "title: First\n", "", 0},
		{[]string{"show", "--deleted", "iteration", "1"}, "", "xp show: flag provided but not defined: -deleted\n", 2},
		{[]string{"close", "--project", "feature-a", "iteration", "2"}, `Iteration 2 is now closed, finished.` + "\n", "", 0},
		{[]string{"close", "--project", "feature-a", "2"}, "", `xp close: name the type of what to close, as in "close iteration <number>"` + "\n", 2},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || !strings.HasPrefix(stderr, run.stderr) ||
			(run.stderr == "") != (stderr == "") || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

func TestAWordOfTheCommandLineWhereANumberIsExpectedWithoutATypeBeforeItIsAWrongUseThatReadsNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for _, run := range []struct {
		args   []string
		stderr string
	}{
		{[]string{"edit", "--title", "Renamed", "settings"}, `xp edit: "settings" is a word of the command line, not a number`},
		{[]string{"edit", "--title", "Renamed", "text"}, `xp edit: "text" is a word of the command line, not a number`},
		{[]string{"edit", "--title", "Renamed", "iteration"}, `xp edit: "iteration" is a word of the command line, not a number`},
		{[]string{"show", "--deleted", "settings"}, `xp show: "settings" is a word of the command line, not a number`},
		{[]string{"show", "--deleted", "text"}, `xp show: "text" is a word of the command line, not a number`},
		{[]string{"show", "done"}, `xp show: "done" is a word of the command line, not a number`},
		{[]string{"show", "list"}, `xp show: "list" is a word of the command line, not a number`},
		{[]string{"status", "settings", "done"}, `xp status: "settings" is a word of the command line, not a number`},
		{[]string{"move", "--iteration", "1", "settings"}, `xp move: "settings" is a word of the command line, not a number`},
		{[]string{"delete", "settings"}, `xp delete: "settings" is a word of the command line, not a number`},
		{[]string{"close", "--project", "feature-a", "closed"}, `xp close: "closed" is a word of the command line, not a number`},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != "" || !strings.HasPrefix(stderr, run.stderr+"\nusage: xp <verb>") || status != 2 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2",
				run.args, stdout, stderr, status, run.stderr)
		}
	}
}
