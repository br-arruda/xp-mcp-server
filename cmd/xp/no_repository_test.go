package main_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func projectFiles(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(recordPath("*/project.md"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAProjectWithNoRepositoryGoesFromItsCreationToAnotherFolder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	folder, other := t.TempDir(), t.TempDir()

	stdout, stderr, status := runXP(t, folder, "create", "project", "-o", "acme", "notes")
	if stdout != "" || status != 1 || !strings.Contains(stderr, "give --no-repository, or write create-without-repository = true in ") || len(projectFiles(t)) != 0 {
		t.Errorf("xp create project with nobody to ask: printed %q, error output %q, exit status %d; want the flag, the key and nothing created", stdout, stderr, status)
	}
	mustRun(t, folder, "create", "project", "-o", "acme", "--no-repository", "notes")
	mustRun(t, folder, "create", "iteration", "First")
	mustRun(t, folder, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It works.", "One")
	gittest.WriteFile(t, recordPath("notes/docs/contract.md"), "# Contract\n")
	table := "# The record\n\n| Line | When |\n|---|---|\n| `**Status:**` | always |\n"
	decision := recordPath("notes/docs/decisions/ADR-001-record.md")
	gittest.WriteFile(t, decision, table)

	if settings := mustRun(t, folder, "show", "settings"); !regexp.MustCompile(`\| decisions +\| local +\| docs/decisions/ `).MatchString(settings) {
		t.Errorf("xp show settings printed %q, want the decisions among the records", settings)
	}
	if got := mustRun(t, folder, "show", "document", "contract"); got != "# Contract\n" {
		t.Errorf("xp show document contract printed %q, want the file", got)
	}
	if stdout, _, status := runXP(t, folder, "check", "decisions", decision); status != 1 || !strings.Contains(stdout, "The form of the decisions is the table of") {
		t.Errorf("xp check decisions printed %q, exit status %d; want the line that the decision lacks", stdout, status)
	}
	mustRun(t, folder, "status", "1", "in_progress")

	mustRun(t, other, "use", "notes")
	checkProjectOf(t, other, "notes")
	if said := mustRun(t, other, "use"); !strings.Contains(said, `Project "notes" of the organization "acme", the default of `) {
		t.Errorf("xp use printed %q, want the default of the folder", said)
	}
	mustRun(t, other, "use", "--clear")
	if _, stderr, status := runXP(t, other, "backlog"); status != 1 || !strings.Contains(stderr, "xp use <project>") {
		t.Errorf("xp backlog with no default: error output %q, exit status %d; want what to run", stderr, status)
	}
	checkProjectOf(t, folder, "notes")
}

func TestAtATerminalAProjectWithNoRepositoryIsCreatedOnlyWithAYes(t *testing.T) {
	const question = "will live among the records"
	for answer, isCreated := range map[string]bool{"": false, "n": false, "y": true} {
		t.Run("the answer "+answer, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)

			seen, status := atATerminal(t, t.TempDir(), answer+"\n", "create project -o acme notes")

			if isCreated {
				checkSeen(t, seen, status, 0, question, `Project "notes" created`)
			} else {
				checkSeen(t, seen, status, 1, question, "nothing was created")
			}
			if got := len(projectFiles(t)); (got == 1) != isCreated {
				t.Errorf("there are %d projects after the answer %q", got, answer)
			}
		})
	}
}

func TestTheKeyOfTheConfigurationAnswersForThePerson(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xp", "config.toml")
	gittest.WriteFile(t, config, "create-without-repository = true\n"+mustRead(t, config))

	seen, _ := atATerminal(t, t.TempDir(), "y\n", "create project -o acme notes")

	if strings.Contains(seen, "will live among the records") || len(projectFiles(t)) != 1 {
		t.Errorf("with the key, xp showed %q, want the project and no question about its repository", seen)
	}
}

func TestTheDefaultOfAFolderThatBecameARepositoryIsTakenAwayAsTheRefusalSays(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	folder := t.TempDir()
	for _, organization := range []string{"acme", "beta"} {
		if _, stderr, status := runXP(t, folder, "create", "project", "-o", organization, "--no-repository", "notes"); status != 0 {
			t.Fatalf("xp create project in %s: error output %q, exit status %d", organization, stderr, status)
		}
	}
	gittest.Git(t, folder, "init", "--quiet")

	if _, stderr, status := runXP(t, folder, "backlog"); status != 1 || !strings.Contains(stderr, "xp use --clear") {
		t.Errorf("xp backlog: error output %q, exit status %d; want the default refused, and how to take it away", stderr, status)
	}
	if said := mustRun(t, folder, "use", "--clear"); !strings.Contains(said, "has no default project any more") {
		t.Errorf("xp use --clear printed %q, want the default taken away", said)
	}
}
