package main_test

import (
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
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

func TestALabelThatIsAWordOfTheCommandLineIsRefusedAtCreationAndNothingIsCreated(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	for _, run := range []struct {
		args  []string
		label string
	}{
		{[]string{"create", "project", "list"}, `the project label "list"`},
		{[]string{"create", "iteration", "iterations", "Second"}, `the iteration label "iterations"`},
		{[]string{"create", "story", "--iteration", "1", "--criterion", "It works.", "story", "Named story"}, `the story label "story"`},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainty", "Why?", "--time-box", "1h", "settings", "Named settings"},
			`the spike label "settings"`},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		want := "xp create: " + run.label + " is a word of the command line; a label cannot be any of: mcp, backlog, list, "
		if stdout != "" || !strings.HasPrefix(stderr, want) || !strings.HasSuffix(stderr, ", item_texts\n") || status != 1 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q... and 1", run.args, stdout, stderr, status, want)
		}
	}
	if listed, _, _ := runXP(t, checkout, "list", "items"); strings.Count(listed, "\n") != 4 {
		t.Errorf("xp list items printed %q, want only story 1", listed)
	}
	if listed, _, _ := runXP(t, checkout, "list", "iterations"); strings.Count(listed, "\n") != 4 {
		t.Errorf("xp list iterations printed %q, want only iteration 1", listed)
	}
	if _, err := os.Stat(core.DatabasePath(home, "acme", "sample", "list")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the database of a project labeled list: %v, want none", err)
	}
}

func TestATypeWordIsAlwaysATypeSoATypeWithoutItsLabelIsAWrongUse(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	for _, run := range []struct {
		args   []string
		stderr string
	}{
		{[]string{"show", "story"}, "xp show: needs <label>\n"},
		{[]string{"show", "--project", "feature-a", "spike"}, "xp show: needs <label>\n"},
		{[]string{"show", "iteration"}, "xp show: needs <label>\n"},
		{[]string{"show", "text"}, "xp show: needs <label>\n"},
		{[]string{"show", "text", "iteration"}, "xp show: needs <label>\n"},
		{[]string{"edit", "text", "--from", "-", "story"}, "xp edit: needs <label>\n"},
		{[]string{"status", "story", "in_progress"}, "xp status: needs <label> <status>\n"},
		{[]string{"recover", "--project", "feature-a", "spike", "pending"}, "xp recover: needs <label> <status>\n"},
		{[]string{"close", "iteration"}, "xp close: needs <label>\n"},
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

func TestTheHelpOfCreateAndOfEachKindItCreatesSaysThatALabelCannotBeAWordOfTheCommandLine(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	for _, args := range [][]string{
		{"create", "--help"}, {"create", "project", "--help"}, {"create", "iteration", "--help"},
		{"create", "story", "--help"}, {"create", "spike", "--help"},
	} {
		stdout, _, status := runXP(t, checkout, args...)

		if want := "A label cannot be a word of the command line"; !strings.Contains(stdout, want) || status != 0 {
			t.Errorf("xp %v printed %q, exit status %d; want a line containing %q and 0", args, stdout, status, want)
		}
	}
}

func TestAWordOfTheCommandLineWhereALabelIsExpectedWithoutATypeBeforeItIsAWrongUseThatReadsNothing(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	labelBypassingTheProduct(t, core.DatabasePath(home, "acme", "sample", "feature-a"), "settings")

	for _, run := range []struct {
		args   []string
		stderr string
	}{
		{[]string{"edit", "--title", "Renamed", "settings"}, `xp edit: "settings" is a word of the command line, not a label`},
		{[]string{"edit", "--title", "Renamed", "text"}, `xp edit: "text" is a word of the command line, not a label`},
		{[]string{"edit", "--title", "Renamed", "iteration"}, `xp edit: "iteration" is a word of the command line, not a label`},
		{[]string{"show", "--deleted", "settings"}, `xp show: "settings" is a word of the command line, not a label`},
		{[]string{"show", "--deleted", "text"}, `xp show: "text" is a word of the command line, not a label`},
		{[]string{"show", "done"}, `xp show: "done" is a word of the command line, not a label`},
		{[]string{"show", "list"}, `xp show: "list" is a word of the command line, not a label`},
		{[]string{"status", "settings", "done"}, `xp status: "settings" is a word of the command line, not a label`},
		{[]string{"move", "--before", "1", "settings"}, `xp move: "settings" is a word of the command line, not a label`},
		{[]string{"delete", "settings"}, `xp delete: "settings" is a word of the command line, not a label`},
		{[]string{"close", "--project", "feature-a", "closed"}, `xp close: "closed" is a word of the command line, not a label`},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != "" || !strings.HasPrefix(stderr, run.stderr+"\nusage: xp <verb>") || status != 2 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2",
				run.args, stdout, stderr, status, run.stderr)
		}
	}
	if shown, _, _ := runXP(t, checkout, "show", "story", "settings"); !strings.HasPrefix(shown, "Story settings: Story one\n") {
		t.Errorf("xp show story settings printed %q, want the story an earlier build labeled settings, unchanged", shown)
	}
}

func TestRightAfterItsTypeAWordOfTheCommandLineIsTheLabelOfARecordAnEarlierBuildWrote(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	labelBypassingTheProduct(t, core.DatabasePath(home, "acme", "sample", "feature-a"), "story")

	for _, run := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"show", "story", "story"}, "Story story: Story one\n"},
		{[]string{"edit", "story", "--title", "Renamed", "story"}, "Story story: Renamed\n"},
		{[]string{"edit", "--title", "Renamed again", "story", "story"}, "Story story: Renamed again\n"},
		{[]string{"status", "story", "story", "done"}, `Story "story" of iteration "1" is now done.` + "\n"},
		{[]string{"show", "text", "--path", "story", "story"}, "/1/story.md\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.stdout)
		}
	}
}

func labelBypassingTheProduct(t *testing.T, database, label string) {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database, RawQuery: "_pragma=busy_timeout(5000)"}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := db.Exec(`UPDATE records SET label = ? WHERE type = 'story'`, label); err != nil {
		t.Fatal(err)
	}
}
