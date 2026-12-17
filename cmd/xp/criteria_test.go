package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const criteriaGiven = "- One.\n- Two.\n- (client) Three."

func TestEditMarksTheCriteriaByTheirPlacesAndPrintsThemWithTheirMarks(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "--acceptance-criteria", criteriaGiven, "1")

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"edit", "--met", "1, 2", "1"}, "\n- [x] One.\n- [x] Two.\n- [ ] (client) Three.\n", "", 0},
		{[]string{"edit", "--not-met", "2", "--title", "Edited", "1"}, "Story 1: Edited\n", "", 0},
		{[]string{"status", "--decisions", "none", "--result", "It is kept.", "1", "done"}, "", "xp status: story 1 cannot be done while these acceptance criteria are not met:\n  2. Two.\n  3. (client) Three.\n", 1},
		{[]string{"edit", "--met", "2,3", "1"}, "", "xp edit: only the person can validate what starts with (client):\n  3. (client) Three.\nAsk them, and only with their yes give --validated-on, the day on which they validated it\n", 1},
		{[]string{"edit", "--met", "2,3", "--validated-on", "2026-12-17", "1"}, "\n- [x] One.\n- [x] Two.\n- [x] (client, 2026-12-17) Three.\n", "", 0},
		{[]string{"edit", "--met", "first", "1"}, "", `give the places of the criteria in their section, such as "1,3"`, 2},
		{[]string{"edit", "--met", "", "1"}, "", `give the places of the criteria in their section, such as "1,3"`, 2},
		{[]string{"status", "--decisions", "none", "--result", "It is kept.", "1", "done"}, "Story 1 of iteration 1 is now done.\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.Contains(stdout, run.stdout) || !strings.Contains(stderr, run.stderr) || (run.stderr == "") != (stderr == "") || status != run.status {
			t.Errorf("xp %q: printed %q, error output %q, exit status %d; want %q, %q and %d", run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

func TestWhatThePersonTicksInTheEditorNeedsNoDayAndWhatComesFromAFileDoes(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "--acceptance-criteria", criteriaGiven, "1")
	_, body := splitRecord(t, recordPath("feature-a/it01/S001.md"))
	ticked := strings.Replace(body, "[ ] (client)", "[x] (client)", 1)
	file := t.TempDir() + "/text.md"
	mustWrite(t, file, ticked)

	_, stderr, status := runXP(t, checkout, "edit", "text", "--from", file, "1")
	if !strings.Contains(stderr, "only the person can validate the acceptance criterion 3") || status != 1 {
		t.Errorf("xp edit text --from: error output %q, exit status %d; want it refused", stderr, status)
	}
	for _, edit := range [][]string{{"edit", "1"}, {"edit", "text", "1"}} {
		standInEditor(t, `sed -i 's/\[ \] (client)/[x] (client)/' "$1"`)
		mustRun(t, checkout, edit...)
		if text := mustRead(t, recordPath("feature-a/it01/S001.md")); !strings.Contains(text, "\n- [x] (client) Three.\n") {
			t.Errorf("after xp %q the file is\n%s\nwant the tick of the person", edit, text)
		}
		mustRun(t, checkout, "edit", "--not-met", "3", "1")
	}
}
