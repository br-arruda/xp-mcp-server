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
