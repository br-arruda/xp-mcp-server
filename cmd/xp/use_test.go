package main_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func checkoutWithProjects(t *testing.T, labels ...string) string {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	for _, label := range labels {
		projectWithAStory(t, checkout, label)
	}
	return checkout
}

func checkProjectOf(t *testing.T, dir, want string, flags ...string) {
	t.Helper()
	stdout, stderr, status := runXP(t, dir, append([]string{"backlog"}, flags...)...)
	if !strings.HasPrefix(stdout, "# Project "+want+"\n") || stderr != "" || status != 0 {
		t.Errorf("xp backlog %v in %s: printed %q, error output %q, exit status %d; want the project %s", flags, dir, stdout, stderr, status, want)
	}
}

func topOf(t *testing.T, dir string) string {
	t.Helper()
	return filepath.FromSlash(strings.TrimSpace(gittest.Git(t, dir, "rev-parse", "--show-toplevel")))
}

func TestTheProjectIsTheOneOfTheFlagThenOfTheVariableThenTheDefaultOfTheFolderThenTheOnlyOne(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a")
	checkProjectOf(t, checkout, "feature-a")
	for _, label := range []string{"feature-b", "feature-c"} {
		projectWithAStory(t, checkout, label)
	}

	if _, stderr, status := runXP(t, checkout, "backlog"); status != 1 || !strings.Contains(stderr, `"feature-a", "feature-b", "feature-c"`) {
		t.Errorf("xp backlog with nothing chosen: error output %q, exit status %d; want the projects listed and 1", stderr, status)
	}
	mustRun(t, checkout, "use", "feature-a")
	checkProjectOf(t, checkout, "feature-a")
	t.Setenv("XP_PROJECT", "feature-b")
	checkProjectOf(t, checkout, "feature-b")
	checkProjectOf(t, checkout, "feature-c", "-p", "feature-c")
	checkProjectOf(t, checkout, "feature-c", "--project", "feature-c")

	mustRun(t, checkout, "status", "1", "in_progress")
	if shown := mustRun(t, checkout, "show", "-p", "feature-b", "1"); !strings.Contains(shown, "in_progress") {
		t.Errorf("the item of feature-b is %q, want it started by the command that named no project", shown)
	}
	for _, other := range []string{"feature-a", "feature-c"} {
		if shown := mustRun(t, checkout, "show", "-p", other, "1"); !strings.Contains(shown, "pending") {
			t.Errorf("the item of %s is %q, want it pending", other, shown)
		}
	}
}

func TestEachFolderHasADefaultOfItsOwnKeptInTheStateOfTheMachineAndNeverInTheCode(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)
	inside := filepath.Join(worktree, "sub")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}

	said := mustRun(t, checkout, "use", "feature-a")
	mustRun(t, inside, "use", "feature-a")
	mustRun(t, inside, "use", "feature-b")

	if want := "Project \"feature-a\" is now the default of " + topOf(t, checkout) + ".\n"; said != want {
		t.Errorf("xp use printed %q, want %q", said, want)
	}
	checkProjectOf(t, checkout, "feature-a")
	checkProjectOf(t, worktree, "feature-b")
	checkProjectOf(t, inside, "feature-b")
	kept, err := os.ReadDir(filepath.Join(gittest.Home(), ".local", "state", "xp", "defaults"))
	if err != nil || len(kept) != 2 {
		t.Errorf("the state of the machine has %v (%v), want one file for each folder", kept, err)
	}
	for _, dir := range []string{checkout, worktree} {
		if changed := gittest.Git(t, dir, "status", "--porcelain", "--ignored"); strings.TrimSpace(changed) != "" {
			t.Errorf("git status in %s = %q, want nothing written in the code", dir, changed)
		}
	}
}

func TestUseAloneSaysTheProjectAndWhereItComesFrom(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a")
	check := func(want string) {
		t.Helper()
		if said := mustRun(t, checkout, "use"); said != want+"\n" {
			t.Errorf("xp use printed %q, want %q", said, want)
		}
	}

	check(`Project "feature-a", the only one of this repository.`)
	projectWithAStory(t, checkout, "feature-b")
	if stdout, stderr, status := runXP(t, checkout, "use"); stdout != "" || status != 1 || !strings.Contains(stderr, `"feature-a", "feature-b"`) {
		t.Errorf("xp use with nothing chosen: printed %q, error output %q, exit status %d; want the projects listed and 1", stdout, stderr, status)
	}
	mustRun(t, checkout, "use", "feature-b")
	check(`Project "feature-b", the default of ` + topOf(t, checkout) + `.`)
	t.Setenv("XP_PROJECT", "feature-a")
	check(`Project "feature-a", from the variable XP_PROJECT.`)

	var asJSON map[string]string
	if err := json.Unmarshal([]byte(mustRun(t, checkout, "use", "--output", "json")), &asJSON); err != nil {
		t.Fatal(err)
	}
	if asJSON["project"] != "feature-a" || asJSON["from"] != "variable" {
		t.Errorf("xp use --output json = %v, want the project and that it is from the variable", asJSON)
	}
	if said, want := mustRun(t, checkout, "use", "feature-b"), "The variable XP_PROJECT is set and comes first: here it is still project \"feature-a\".\n"; !strings.HasSuffix(said, want) {
		t.Errorf("xp use under another XP_PROJECT printed %q, want it to end with %q", said, want)
	}
}

func TestADefaultOrAVariableThatNamesNoProjectIsRefusedWithWhatToRunAlsoWithOnlyOneProject(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	mustRun(t, checkout, "use", "feature-b")
	if err := os.RemoveAll(recordPath("feature-b")); err != nil {
		t.Fatal(err)
	}
	refused := func(says ...string) {
		t.Helper()
		for _, args := range [][]string{{"backlog"}, {"use"}, {"status", "1", "in_progress"}, {"create", "iteration", "Second"}} {
			stdout, stderr, status := runXP(t, checkout, args...)
			for _, each := range says {
				if stdout != "" || status != 1 || !strings.Contains(stderr, each) {
					t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q and 1", args, stdout, stderr, status, each)
				}
			}
		}
	}

	refused(`"feature-b"`, "the default of "+topOf(t, checkout), `xp use <project>`, `"feature-a"`)
	t.Setenv("XP_PROJECT", "feature-z")
	refused("XP_PROJECT", `"feature-z"`, `"feature-a"`)
	checkProjectOf(t, checkout, "feature-a", "-p", "feature-a")
	t.Setenv("XP_PROJECT", "")
	mustRun(t, checkout, "use", "feature-a")
	checkProjectOf(t, checkout, "feature-a")
}

func TestUseRefusesAProjectThatDoesNotExistAndKeepsTheDefaultThatWasThere(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	mustRun(t, checkout, "use", "feature-a")

	if stdout, stderr, status := runXP(t, checkout, "use", "feature-z"); stdout != "" || status != 1 || !strings.Contains(stderr, `project "feature-z" does not exist`) {
		t.Errorf("xp use feature-z: printed %q, error output %q, exit status %d; want it refused with 1", stdout, stderr, status)
	}
	if _, stderr, status := runXP(t, checkout, "use", "feature-a", "feature-b"); status != 2 || !strings.HasPrefix(stderr, "xp use: ") {
		t.Errorf("xp use with two projects: error output %q, exit status %d; want 2", stderr, status)
	}
	checkProjectOf(t, checkout, "feature-a")
}

func TestAFileOfADefaultThatCannotBeReadIsRefusedWithItsPathAndNotTakenForNone(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a")
	mustRun(t, checkout, "use", "feature-a")
	files, err := filepath.Glob(filepath.Join(gittest.Home(), ".local", "state", "xp", "defaults", "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files of defaults = %v (%v), want one", files, err)
	}
	mustWrite(t, files[0], "{")

	if _, stderr, status := runXP(t, checkout, "backlog"); status != 1 || !strings.Contains(stderr, files[0]) || !strings.Contains(stderr, "xp use <project>") {
		t.Errorf("xp backlog with a broken default: error output %q, exit status %d; want the file, what to run and 1", stderr, status)
	}
	checkProjectOf(t, checkout, "feature-a", "-p", "feature-a")
	mustRun(t, checkout, "use", "feature-a")
	checkProjectOf(t, checkout, "feature-a")
}

func TestTheShortAndTheLongFlagOfTheProjectAreOne(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")

	_, stderr, status := runXP(t, checkout, "backlog", "-p", "feature-a", "--project", "feature-b")

	if want := "xp backlog: --project is given more than once; give it only once\n"; stderr != want || status != 2 {
		t.Errorf("xp backlog -p a --project b: error output %q, exit status %d; want %q and 2", stderr, status, want)
	}
}
