package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const formOfDecisions = "# ADR-001 — How the decisions are recorded\n\n## Decision\n\n| Line | When |\n|---|---|\n" +
	"| `# ADR-<NNN> — <text>` | always |\n| `## Decision` | always |\n"

func decision(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, file, text)
}

func TestADecisionThatDepartsFromTheFormOfTheProjectIsRefusedWithNoRecordsAndNothingIsWritten(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	folder := t.TempDir()
	form, right, wrong := filepath.Join("docs", "decisions", "ADR-001-form.md"), filepath.Join("docs", "decisions", "ADR-002-right.md"),
		filepath.Join("docs", "decisions", "ADR-003-wrong.md")
	decision(t, filepath.Join(folder, form), formOfDecisions)
	decision(t, filepath.Join(folder, right), "# ADR-002 — Right\n\n## Decision\n")
	decision(t, filepath.Join(folder, wrong), "# ADR-003 — Wrong\n\n## Decision\n\n## Notes\n")

	stdout, stderr, status := runXP(t, folder, "check", "decisions", form, right, wrong)
	sound, _, soundStatus := runXP(t, folder, "check", "decisions", form, right)

	want := "The form of the decisions is the table of " + form + ".\n\n**To correct by hand:**\n\n- " + wrong +
		":5: the section `## Notes` is not in the form; take it out, or make it one of level 3 inside another\n"
	if stdout != want || stderr != "" || status != 1 {
		t.Errorf("xp check decisions: printed\n%s\nerror output %q, exit status %d; want\n%s\nnothing and 1", stdout, stderr, status, want)
	}
	if want := "The form of the decisions is the table of " + form + ". There is nothing to correct in it.\n"; sound != want || soundStatus != 0 {
		t.Errorf("xp check decisions of what is right: printed %q, exit status %d; want %q and 0", sound, soundStatus, want)
	}
	if left, err := os.ReadDir(home); err != nil || len(left) > 0 {
		t.Errorf("the home has %v (%v), want nothing written", left, err)
	}
}

func TestWithNoTableOfTheFormNoDecisionIsRefusedAndItIsSaid(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	folder := t.TempDir()
	decision(t, filepath.Join(folder, "docs", "ADR-001-a.md"), "# Anything\n")

	stdout, stderr, status := runXP(t, folder, "check", "decisions", filepath.Join("docs", "ADR-001-a.md"))

	want := "No decision in docs has the table `| Line | When |` that says the form of the others, so there is nothing to check them against.\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
}

func TestTheFormIsLookedForWhereTheSettingsOfTheProjectSayThatTheDecisionsAre(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "settings", "--storage", "repository", "--path", "docs/adr/", "decisions")
	decision(t, filepath.Join(checkout, "docs", "adr", "ADR-001-form.md"), formOfDecisions)
	older := filepath.Join("docs", "adr", "older", "ADR-002-a.md")
	decision(t, filepath.Join(checkout, older), "# ADR-002 — A title\n")

	stdout, stderr, status := runXP(t, checkout, "check", "decisions", older)

	if want := "- " + older + ":1: there is no `## Decision`; write it below `# ADR-<NNN> — <text>`\n"; !strings.HasSuffix(stdout, want) || stderr != "" || status != 1 {
		t.Errorf("printed\n%s\nerror output %q, exit status %d; want it to end with %q, nothing and 1", stdout, stderr, status, want)
	}
}

func TestAProjectWhoseDecisionsAreInsideTheFolderOfAnotherHasItsOwnForm(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "app")
	mustRun(t, checkout, "create", "project", "web")
	mustRun(t, checkout, "edit", "settings", "--project", "web", "--storage", "repository", "--path", "docs/decisions/web/", "decisions")
	inWeb := filepath.Join("docs", "decisions", "web")
	decision(t, filepath.Join(checkout, "docs", "decisions", "ADR-001-form.md"), formOfDecisions)
	decision(t, filepath.Join(checkout, inWeb, "ADR-001-form.md"), strings.ReplaceAll(formOfDecisions, "## Decision", "## Choice"))
	for _, file := range []string{filepath.Join(inWeb, "ADR-002-a.md"), filepath.Join(inWeb, "older", "ADR-002-a.md")} {
		decision(t, filepath.Join(checkout, file), "# ADR-002 — A title\n\n## Choice\n")

		stdout, stderr, status := runXP(t, checkout, "check", "decisions", file)

		if !strings.Contains(stdout, filepath.Join(inWeb, "ADR-001-form.md")+". There is nothing to correct") || stderr != "" || status != 0 {
			t.Errorf("%s: printed\n%s\nerror output %q, exit status %d; want nothing to correct by the table of web", file, stdout, stderr, status)
		}
	}
}

func TestATableOfTheFormThatCannotBeFollowedIsAnError(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	folder := t.TempDir()
	mustWrite(t, filepath.Join(folder, "ADR-001-form.md"), strings.Replace(formOfDecisions, "always", "often", 1))

	stdout, stderr, status := runXP(t, folder, "check", "decisions", "ADR-001-form.md")

	if want := "xp check: ADR-001-form.md:7: this row does not say when; "; stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
		t.Errorf("printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
	}
}

func TestCheckingTheDecisionsNeedsTheFiles(t *testing.T) {
	gittest.IsolateFromTheUser(t)

	stdout, stderr, status := runXP(t, t.TempDir(), "check", "decisions")

	if want := "xp check: needs <file>...\nusage: xp <verb>"; stdout != "" || !strings.HasPrefix(stderr, want) || status != 2 {
		t.Errorf("printed %q, error output %q, exit status %d; want nothing, %q and 2", stdout, stderr, status, want)
	}
}
