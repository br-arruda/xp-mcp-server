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
		{[]string{"edit", "--not-met", "2", "--title", "Edited", "1"}, "# Story 1: Edited\n", "", 0},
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
	_, body := splitRecord(t, recordPath("feature-a/stories/S001.md"))
	ticked := strings.Replace(body, "[ ] (client)", "[x] (client)", 1)
	file := t.TempDir() + "/text.md"
	mustWrite(t, file, ticked)

	_, stderr, status := runXP(t, checkout, "edit", "text", "--from", file, "1")
	if !strings.Contains(stderr, "only the person can validate the acceptance criterion 3") || status != 1 {
		t.Errorf("xp edit text --from: error output %q, exit status %d; want it refused", stderr, status)
	}
	for _, edit := range [][]string{{"edit", "1"}, {"edit", "text", "1"}} {
		standInEditor(t, replaces(t, "", "[ ] (client)", "[x] (client)"))
		mustRun(t, checkout, edit...)
		if text := mustRead(t, recordPath("feature-a/stories/S001.md")); !strings.Contains(text, "\n- [x] (client) Three.\n") {
			t.Errorf("after xp %q the file is\n%s\nwant the tick of the person", edit, text)
		}
		mustRun(t, checkout, "edit", "--not-met", "3", "1")
	}
}

func TestListCriteriaPrintsWhatIsLeftFirstWhatHoldsOthersBackAndTheBacklogCountsTheValidations(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "--acceptance-criteria", criteriaGiven, "1")
	mustRun(t, checkout, "edit", "--met", "1", "1")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- (client) Four.", "--priority", "high", "Story two")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] Five.", "--depends-on", "1", "Story three")

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "criteria"}, "# Project feature-a\n\n" +
			"## Story 1: Story one\n\nIteration 1, ready, normal priority; 1 of 3 met; 1 item waits for it\n\n- **2.** Two.\n- **3.** (client) Three.\n\n" +
			"## Story 2: Story two\n\nIteration 1, ready, high priority; 0 of 1 met\n\n- **1.** (client) Four.\n"},
		{[]string{"list", "criteria", "--client", "--status", "pending", "--iteration", "1", "S001"}, "# Project feature-a\n\n" +
			"## Story 1: Story one\n\nIteration 1, ready, normal priority; 1 of 3 met; 1 item waits for it\n\n- **3.** (client) Three.\n"},
		{[]string{"list", "criteria", "3"}, "# Project feature-a\n\nNo acceptance criterion chosen is left to meet.\n"},
		{[]string{"backlog"}, "# Project feature-a\n\n2 validations wait for you: `xp list criteria --client`\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)
		if !strings.HasPrefix(stdout, run.want) || stderr != "" || status != 0 {
			t.Errorf("xp %q: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.want)
		}
	}
	asJSON, _, _ := runXP(t, checkout, "list", "criteria", "--output", "json", "--client", "2")
	if !strings.Contains(asJSON, `"waiting_items": 0`) || !strings.Contains(asJSON, `"is_of_client": true`) || strings.Contains(asJSON, `"Story one"`) {
		t.Errorf("xp list criteria --output json printed %s, want story 2 with its fields", asJSON)
	}
	mustRun(t, checkout, "edit", "--met", "1", "--validated-on", "2026-12-17", "2")
	mustRun(t, checkout, "edit", "--met", "3", "--validated-on", "2026-12-17", "1")
	if backlog, _, _ := runXP(t, checkout, "backlog"); strings.Contains(backlog, "validation") {
		t.Errorf("xp backlog with no validation waiting printed %q, want no line of them", backlog)
	}
}

func TestListCriteriaPrintsTheMarkOfTheClientAsItIsWritten(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "--acceptance-criteria", "- [ ] (client, 2026-12-01) Seen once, then not.", "1")

	stdout, stderr, status := runXP(t, checkout, "list", "criteria")
	if !strings.Contains(stdout, "\n- **1.** (client, 2026-12-01) Seen once, then not.\n") || stderr != "" || status != 0 {
		t.Errorf("xp list criteria: printed %q, error output %q, exit status %d; want the mark with its day", stdout, stderr, status)
	}
}
