package main_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
)

func checkoutWithProjects(t *testing.T, labels ...string) string {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	for _, label := range labels {
		projectWithAStory(t, checkout, label)
	}
	if len(labels) > 0 {
		mustRun(t, checkout, "use", "--clear")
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
	checkProjectOf(t, checkout, "feature-c")
	mustRun(t, checkout, "use", "--clear")

	if _, stderr, status := runXP(t, checkout, "backlog"); status != 1 || !strings.Contains(stderr, `"feature-a", "feature-b", "feature-c", or set the one of this folder with xp use <project>`) {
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

	if want := "Project \"feature-a\" of the organization \"acme\" is now the default of " + topOf(t, checkout) + ".\n"; said != want {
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

	check(`Project "feature-a" of the organization "acme", the only one of this repository.`)
	projectWithAStory(t, checkout, "feature-b")
	mustRun(t, checkout, "use", "--clear")
	if stdout, stderr, status := runXP(t, checkout, "use"); stdout != "" || status != 1 || !strings.Contains(stderr, `"feature-a", "feature-b"`) {
		t.Errorf("xp use with nothing chosen: printed %q, error output %q, exit status %d; want the projects listed and 1", stdout, stderr, status)
	}
	mustRun(t, checkout, "use", "feature-b")
	check(`Project "feature-b" of the organization "acme", the default of ` + topOf(t, checkout) + `.`)
	t.Setenv("XP_PROJECT", "feature-a")
	check(`Project "feature-a" of the organization "acme", from the variable XP_PROJECT.`)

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
	file := fileOfTheDefault(t)
	for _, broken := range []string{"{", `{"folder":"any","project":"feature-a","mark":"clone of acme/sample"}`} {
		mustWrite(t, file, broken)
		if _, stderr, status := runXP(t, checkout, "backlog"); status != 1 || !strings.Contains(stderr, file) || !strings.Contains(stderr, "xp use <project>") {
			t.Errorf("xp backlog with the default %s: error output %q, exit status %d; want the file, what to run and 1", broken, stderr, status)
		}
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

func TestADefaultIsNotTheOneOfAnotherWorktreeCreatedLaterInTheSamePlace(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "beta")
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)
	setWhenMade(t, worktree, time.Now().Add(-time.Hour))
	mustRun(t, worktree, "use", "beta")
	gittest.Git(t, worktree, "-c", "user.name=ana", "-c", "user.email=ana@example.com", "commit", "--quiet", "--allow-empty", "--message", "More")
	gittest.Git(t, worktree, "checkout", "--quiet", "-b", "other")
	gittest.Git(t, worktree, "worktree", "repair")
	checkProjectOf(t, worktree, "beta")

	takeAway(t, checkout, worktree)
	gittest.Git(t, checkout, "worktree", "prune")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)

	checkDefaultRefused(t, worktree)
	checkProjectOf(t, worktree, "alpha", "-p", "alpha")
	mustRun(t, worktree, "use", "alpha")
	checkProjectOf(t, worktree, "alpha")
}

func TestTheDefaultOfACloneIsOfItsPlaceAndItsRepositoryAlsoWithATemplateThatHasNoFile(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "gamma")
	clone := filepath.Join(t.TempDir(), "clone")
	t.Setenv("GIT_TEMPLATE_DIR", t.TempDir())
	again := func(address string) {
		t.Helper()
		takeAway(t, checkout, clone)
		gittest.Git(t, checkout, "clone", "--quiet", checkout, clone)
		gittest.Git(t, clone, "remote", "set-url", "origin", address)
	}
	t.Chdir(checkout)
	again("https://ana:secret@github.com/acme/other.git")
	if _, err := os.Stat(filepath.Join(clone, ".git", "description")); !os.IsNotExist(err) {
		t.Fatalf("the clone has a description (%v), want none", err)
	}
	projectWithAStory(t, clone, "beta")
	mustRun(t, clone, "use", "beta")
	if kept := mustRead(t, fileOfTheDefault(t)); strings.Contains(kept, "secret") || strings.Contains(kept, "github.com") || !strings.Contains(kept, "acme/other") {
		t.Errorf("the file of the default is %q, want the repository and nothing else of its address", kept)
	}

	again("git@github.com:acme/other.git")
	checkProjectOf(t, clone, "beta")
	again(origin)
	checkDefaultRefused(t, clone)
	mustRun(t, clone, "use", "gamma")
	checkProjectOf(t, clone, "gamma")
}

func TestADefaultIsRefusedWhereACloneAndAWorktreeTookThePlaceOfEachOther(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "beta")
	place := filepath.Join(t.TempDir(), "place")
	t.Setenv("GIT_TEMPLATE_DIR", t.TempDir())
	clone := func() {
		gittest.Git(t, checkout, "clone", "--quiet", checkout, place)
		gittest.Git(t, place, "remote", "set-url", "origin", origin)
	}
	clone()
	mustRun(t, place, "use", "beta")
	takeAway(t, checkout, place)

	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", place)
	checkDefaultRefused(t, place)
	mustRun(t, place, "use", "beta")
	takeAway(t, checkout, place)
	gittest.Git(t, checkout, "worktree", "prune")
	clone()
	checkDefaultRefused(t, place)
}

func TestTheDefaultOfAWorktreeIsKeptByTheSecondInWhichGitMadeIt(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "beta")
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)
	made := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	setWhenMade(t, worktree, made.Add(700*time.Millisecond))
	mustRun(t, worktree, "use", "beta")

	setWhenMade(t, worktree, made)
	checkProjectOf(t, worktree, "beta")
	setWhenMade(t, worktree, made.Add(time.Second))
	checkDefaultRefused(t, worktree)
}

func TestADefaultWithNoMarkOfItsCheckoutIsRefused(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "beta")
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)
	for _, dir := range []string{checkout, worktree} {
		mustRun(t, dir, "use", "beta")
		for _, before := range []string{`{"folder":"any","organization":"acme","project":"beta"}`, `{"folder":"any","organization":"acme","project":"beta","made":"2026-12-17T10:00:00.7Z"}`} {
			mustWrite(t, fileOfTheDefault(t), before)
			checkDefaultRefused(t, dir)
		}
		mustRun(t, dir, "use", "--clear")
	}
}

// Windows removes no folder that a process is in, and the test is in the one where it last ran xp. It leaves by the
// system, because Chdir of the test would keep the folder open.
func takeAway(t *testing.T, elsewhere, folder string) {
	t.Helper()
	if err := errors.Join(os.Chdir(elsewhere), inuse.RemoveAll(folder)); err != nil {
		t.Fatal(err)
	}
}

func fileOfTheDefault(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(gittest.Home(), ".local", "state", "xp", "defaults", "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files of defaults = %v (%v), want one", files, err)
	}
	return files[0]
}

func setWhenMade(t *testing.T, worktree string, when time.Time) {
	t.Helper()
	gitDir := strings.TrimSpace(gittest.Git(t, worktree, "rev-parse", "--absolute-git-dir"))
	if err := os.Chtimes(filepath.Join(gitDir, "commondir"), when, when); err != nil {
		t.Fatal(err)
	}
}

func checkDefaultRefused(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{{"create", "story", "Lost"}, {"backlog"}, {"use"}} {
		stdout, stderr, status := runXP(t, dir, args...)
		if stdout != "" || status != 1 || !strings.Contains(stderr, `"beta"`) || !strings.Contains(stderr, "xp use <project>") || !strings.Contains(stderr, "xp use --clear") {
			t.Errorf("xp %v in %s: printed %q, error output %q, exit status %d; want the default refused with what to run", args, dir, stdout, stderr, status)
		}
	}
}

func TestUseWithClearTakesTheDefaultOfTheFolderAwayAlsoOneThatIsRefused(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "beta")
	mustRun(t, checkout, "use", "beta")
	if err := os.RemoveAll(recordPath("beta")); err != nil {
		t.Fatal(err)
	}

	if said, want := mustRun(t, checkout, "use", "--clear"), topOf(t, checkout)+" has no default project any more.\n"; said != want {
		t.Errorf("xp use --clear printed %q, want %q", said, want)
	}
	checkProjectOf(t, checkout, "alpha")
	if said, want := mustRun(t, checkout, "use", "--clear"), topOf(t, checkout)+" had no default project.\n"; said != want {
		t.Errorf("xp use --clear again printed %q, want %q", said, want)
	}
	if _, stderr, status := runXP(t, checkout, "use", "--clear", "alpha"); status != 2 || !strings.Contains(stderr, "--clear") {
		t.Errorf("xp use --clear alpha: error output %q, exit status %d; want 2", stderr, status)
	}
}

func TestUseRefusesAnEmptyProjectAndKeepsTheDefault(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha", "beta")
	mustRun(t, checkout, "use", "beta")
	t.Setenv("XP_PROJECT", "alpha")

	if stdout, stderr, status := runXP(t, checkout, "use", ""); stdout != "" || status != 2 || !strings.Contains(stderr, "empty") {
		t.Errorf(`xp use "": printed %q, error output %q, exit status %d; want it refused with 2`, stdout, stderr, status)
	}
	t.Setenv("XP_PROJECT", "")
	checkProjectOf(t, checkout, "beta")
}

func TestEachTextAnswerOfAWriteNamesTheProjectWhereThereAreSeveral(t *testing.T) {
	checkout := checkoutWithProjects(t, "alpha")
	const line = "In project alpha:\n"
	if said := mustRun(t, checkout, "create", "iteration", "Second"); strings.Contains(said, "project") {
		t.Errorf("with one project xp create iteration printed %q, want no project", said)
	}
	projectWithAStory(t, checkout, "beta")
	mustRun(t, checkout, "use", "alpha")
	notes := filepath.Join(t.TempDir(), "notes.md")
	mustWrite(t, notes, "## Notes\n\nMore.\n")

	for _, args := range [][]string{
		{"create", "iteration", "Third"}, {"create", "story", "Two"}, {"create", "spike", "Three"}, {"create", "bug", "Four"},
		{"edit", "--title", "Other", "1"}, {"edit", "text", "--append", "--from", notes, "1"}, {"edit", "iteration", "--title", "Renamed", "2"},
		{"move", "--iteration", "backlog", "1"}, {"move", "--iteration", "1", "1"}, {"status", "1", "in_progress"},
		{"delete", "2"}, {"recover", "2", "pending"}, {"close", "iteration", "2"},
	} {
		said := mustRun(t, checkout, args...)
		if !strings.HasPrefix(said, line) || len(said) == len(line) {
			t.Errorf("xp %v printed %q, want it to start with %q", args, said, line)
		}
	}
	for _, args := range [][]string{{"show", "1"}, {"backlog"}, {"edit", "settings", "--mode", "none", "worktrees"}} {
		if said := mustRun(t, checkout, args...); strings.Contains(said, line) || !strings.Contains(said, "alpha") {
			t.Errorf("xp %v printed %q, want the project as it already says it", args, said)
		}
	}
}

func TestUseTakesTheOrganizationAndKeepsItWithTheProject(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)
	want := "Project \"support\" of the organization \"beta\" is now the default of " + topOf(t, checkout) + ".\n"

	if said := mustRun(t, checkout, "use", "-o", "beta", "support"); said != want {
		t.Errorf("xp use -o beta support printed %q, want %q", said, want)
	}

	checkProjectOf(t, checkout, "support")
	checkProjectOf(t, checkout, "feature-a", "-o", "acme")
	t.Setenv("XP_ORGANIZATION", "acme")
	checkProjectOf(t, checkout, "feature-a")
	want += "The variable XP_ORGANIZATION is set and comes first: here a command is still of the organization \"acme\".\n"
	if said := mustRun(t, checkout, "use", "-o", "beta", "support"); said != want {
		t.Errorf("xp use under another XP_ORGANIZATION printed %q, want %q", said, want)
	}
}

func TestAProjectCreatedInACheckoutIsSaidToBeTheDefaultOfItsFolder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	if said, want := mustRun(t, checkout, "create", "project", "web"), saysCreated(t, checkout, "web")+"\n"; said != want {
		t.Errorf("xp create project printed %q, want %q", said, want)
	}
	if said := mustRun(t, checkout, "use"); !strings.Contains(said, `"web" of the organization "acme", the default of `) {
		t.Errorf("xp use printed %q, want the project that was created", said)
	}
}

func TestADefaultThatCannotBeReadIsPassedOverByACommandThatNamesAnotherOrganization(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)
	projectWithAStory(t, gittest.NewCheckout(t, "https://example.com/beta/desk.git"), "desk")
	for _, kept := range []string{`{"folder":"any","project":"feature-a","mark":"clone of acme/sample"}`, "{"} {
		mustRun(t, checkout, "use", "feature-a")
		mustWrite(t, fileOfItsDefault(t, checkout), kept)

		if _, stderr, status := runXP(t, checkout, "backlog", "-o", "beta"); status != 1 || !strings.Contains(stderr, `with one of "desk", "support"`) {
			t.Errorf("xp backlog -o beta with the default %s: error output %q, exit status %d; want the projects of beta", kept, stderr, status)
		}
		for _, args := range [][]string{{"backlog"}, {"backlog", "-o", "acme"}} {
			if _, stderr, status := runXP(t, checkout, args...); status != 1 || !strings.Contains(stderr, "xp use <project>") {
				t.Errorf("xp %v with the default %s: error output %q, exit status %d; want what to run", args, kept, stderr, status)
			}
		}
	}
}

// fileOfItsDefault is for where other folders have defaults too.
func fileOfItsDefault(t *testing.T, checkout string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(gittest.Home(), ".local", "state", "xp", "defaults", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		var kept struct{ Folder string }
		if json.Unmarshal([]byte(mustRead(t, file)), &kept) == nil && kept.Folder == topOf(t, checkout) {
			return file
		}
	}
	t.Fatalf("no default of %s in %q", checkout, files)
	return ""
}

func TestTheTextAnswerOfAWriteNamesTheOrganizationWhereTheMachineHasOthers(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)

	for _, c := range []struct {
		want string
		args []string
	}{
		{"In project feature-a of the organization acme:\n", []string{"create", "iteration", "Second"}},
		{"In project support of the organization beta:\n", []string{"create", "iteration", "-o", "beta", "-p", "support", "Second"}},
		{"Project \"web\" of the organization \"acme\" created;", []string{"create", "project", "web"}},
	} {
		if said := mustRun(t, checkout, c.args...); !strings.HasPrefix(said, c.want) {
			t.Errorf("xp %v printed %q, want it to start with %q", c.args, said, c.want)
		}
	}
}
