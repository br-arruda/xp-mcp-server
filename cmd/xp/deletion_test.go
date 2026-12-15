package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestDeleteMarksAnItemDeletedAndRecoverBringsItBackWithTheStatusItHad(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")
	before, err := workspace.ReadItem(core.ItemLabels{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"delete", "1"}, `Story "1" of iteration "1" is now deleted; it was pending.` + "\n", "", 0},
		{[]string{"delete", "1"}, "", `xp delete: story "1" is already deleted since `, 1},
		{[]string{"recover", "1", "done"}, "", `xp recover: story "1" was pending when it was deleted, and it comes back only as pending; ` +
			`"xp status" changes its status after the recovery, under the usual rules` + "\n", 1},
		{[]string{"recover", "--project", "feature-a", "1", "pending"}, `Story "1" of iteration "1" is back, pending.` + "\n", "", 0},
		{[]string{"recover", "1", "pending"}, "", `xp recover: story "1" is not deleted` + "\n", 1},
		{[]string{"delete", "--output", "json", "1"}, `"status_before_deletion": "pending"`, "", 0},
		{[]string{"recover", "--output", "yaml", "1", "pending"}, "status: pending\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || (run.stdout == "") != (stdout == "") ||
			!strings.HasPrefix(stderr, run.stderr) || (run.stderr == "") != (stderr == "") || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
	if after, err := workspace.ReadItem(core.ItemLabels{Label: "1"}); err != nil || after.Version != before.Version {
		t.Errorf("story after deleting and recovering it = %+v, %v; want it as before: %+v", after, err, before)
	}
}

func TestBacklogAndShowWithDeletedPrintTheDeletedItemsAndTheOtherCommandsRefuseThem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	empty, _, _ := runXP(t, checkout, "backlog", "--deleted")
	if want := "Project feature-a\n\nThere is no deleted story or spike in this project.\n"; empty != want {
		t.Errorf("xp backlog --deleted with nothing deleted printed %q, want %q", empty, want)
	}
	deleted, err := workspace.DeleteItem(core.ItemLabels{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "backlog", "--deleted")
	want := "Project feature-a\n\nDeleted stories and spikes, with the status each had:\n" +
		"  LABEL  TYPE   ITERATION  STATUS   DELETED" + strings.Repeat(" ", len(deleted.DeletedAt)-len("DELETED")) + "  TITLE\n" +
		"  1      story  1          pending  " + deleted.DeletedAt + "  Story one\n"
	if listed != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog --deleted: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
	shown, stderr, status := runXP(t, checkout, "show", "--deleted", "1")
	if wantStart := "Story 1: Story one\nIteration: 1\nStatus: deleted\nDeleted: " + deleted.DeletedAt + ", was pending\n"; !strings.HasPrefix(shown, wantStart) ||
		!strings.Contains(shown, "  - It works.\n") || stderr != "" || status != 0 {
		t.Errorf("xp show --deleted: printed %q, error output %q, exit status %d; want it starting with %q, nothing and 0",
			shown, stderr, status, wantStart)
	}
	for _, run := range []struct{ args []string }{
		{[]string{"backlog", "--deleted", "--output", "json"}},
		{[]string{"show", "--deleted", "--output", "yaml", "1"}},
	} {
		printed, stderr, status := runXP(t, checkout, run.args...)
		if record := decodeOutput(t, run.args[3], printed); !strings.Contains(printed, deleted.DeletedAt) || record == nil || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want the record with its date of deletion", run.args, printed, stderr, status)
		}
	}
	locked := `"1" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"` + "\n"
	for _, run := range [][]string{{"show", "1"}, {"edit", "--title", "Renamed", "1"}, {"move", "1"}, {"move", "--before", "1", "S1"}, {"status", "1", "done"}} {
		stdout, stderr, status := runXP(t, checkout, run...)
		if want := "xp " + run[0] + ": " + locked; stdout != "" || stderr != want || status != 1 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q and 1", run, stdout, stderr, status, want)
		}
	}
	_, stderr, status = runXP(t, checkout, "show", "--deleted", "S1")
	if want := `xp show: spike "S1" is not deleted` + "\n"; stderr != want || status != 1 {
		t.Errorf("xp show --deleted of a spike not deleted: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}
