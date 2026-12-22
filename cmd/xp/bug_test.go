package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func projectWithABug(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	if created := mustRun(t, checkout, "create", "bug", "--iteration", "1", "--evidence", "It says no.", "It stops"); created != "Bug 2 created in iteration 1.\n" {
		t.Fatalf("xp create bug printed %q", created)
	}
	return checkout
}

func TestABugIsCreatedListedAndChosenByItsTypeItsLetterAndItsPlural(t *testing.T) {
	checkout := projectWithABug(t)

	rows := "\n| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n| 2 | B | normal | ready | - | " + createdOn(t, checkout, "2") + " | It stops | |\n"
	for _, given := range []string{"bug", "B"} {
		if got := unpadded(mustRun(t, checkout, "backlog", "--type", given)); !strings.HasSuffix(got, rows) {
			t.Errorf("xp backlog --type %s printed\n%s\nwant\n%s", given, got, rows)
		}
	}
	if got := unpadded(mustRun(t, checkout, "list", "bugs")); !strings.Contains(got, "\n| 2 | bug | 1 |") || strings.Contains(got, "Story one") {
		t.Errorf("xp list bugs printed\n%s\nwant only the bug", got)
	}
	if got := mustRun(t, checkout, "show", "bug", "B002"); !strings.HasPrefix(got, "# Bug 2: It stops\n") || !strings.HasSuffix(got, "\n## Evidence\n\nIt says no.\n") {
		t.Errorf("xp show bug B002 printed\n%s\nwant the bug with its evidence", got)
	}
	if got := mustRun(t, checkout, "edit", "--evidence", "It says never.", "2"); !strings.HasSuffix(got, "\n## Evidence\n\nIt says never.\n") {
		t.Errorf("xp edit --evidence printed\n%s\nwant the new evidence", got)
	}
}

func TestABugWithNoEvidenceIsNotCreatedAndTheHelpSaysWhatItIs(t *testing.T) {
	checkout := projectWithABug(t)
	const what = "what was seen (the message, the log or the command, with the secrets taken out), where, and what was expected"

	_, stderr, status := runXP(t, checkout, "create", "bug", "--iteration", "1", "It stops again")

	if want := `xp create: the bug is missing the field "evidence": ` + what + "\n"; stderr != want || status != 1 {
		t.Errorf("xp create bug with no evidence: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
	if help := mustRun(t, checkout, "create", "bug", "--help"); !strings.Contains(help, what) {
		t.Errorf("xp create bug --help printed\n%s\nwant what the evidence is", help)
	}
}

func TestABugIsConcludedAtTheCommandLineWithItsRootCause(t *testing.T) {
	checkout := projectWithABug(t)

	_, stderr, status := runXP(t, checkout, "status", "--findings", "Not the network.", "--decisions", "none", "--result", "It goes on.", "2", "done")
	if !strings.Contains(stderr, `needs the root cause in its findings, under a heading "### Root cause"`) || status != 1 {
		t.Errorf("xp status done with no root cause: error output %q, exit status %d; want what is missing and 1", stderr, status)
	}
	mustRun(t, checkout, "edit", "--findings", "Not the network.\n\n### Root cause\n\nThe port.", "2")

	if done := mustRun(t, checkout, "status", "--decisions", "none", "--result", "It goes on.", "2", "done"); done != "Bug 2 of iteration 1 is now done.\n" {
		t.Errorf("xp status done printed %q", done)
	}
}

func TestTheStartAndTheEndOfABugPrintWhatItInterrupts(t *testing.T) {
	checkout := projectWithABug(t)
	mustRun(t, checkout, "status", "1", "in_progress")

	started := mustRun(t, checkout, "status", "2", "in_progress")
	discarded := mustRun(t, checkout, "status", "--reason", "Not one", "2", "discarded")

	if want := "Bug 2 of iteration 1 is now in_progress.\nInterrupted, and to be resumed when bug 2 is closed: story 1, \"Story one\".\n"; started != want {
		t.Errorf("xp status in_progress printed %q, want %q", started, want)
	}
	if want := "Bug 2 of iteration 1 is now discarded.\nTo be resumed, now that bug 2 is closed: story 1, \"Story one\".\n"; discarded != want {
		t.Errorf("xp status discarded printed %q, want %q", discarded, want)
	}
}
