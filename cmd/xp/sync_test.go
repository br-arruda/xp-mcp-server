package main_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const webRemote = "https://git.example.com/acme/records.git"

// hosts answers a checkout, the folder of the remote and how to become each host; git finds at the
// folder what the configuration says to be on the web.
func hosts(t *testing.T) (checkout, remote string, on func(name string)) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout, remote = gittest.NewCheckout(t, origin), filepath.Join(t.TempDir(), "records.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+remote+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", webRemote)
	folder := t.TempDir()
	on = func(name string) {
		// A name of a host may have what no name of a folder can have on Windows.
		home := filepath.Join(folder, url.QueryEscape(name))
		gittest.UseHome(t, home)
		t.Setenv("XP_HOST", name)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		mustWrite(t, filepath.Join(home, ".config/xp/config.toml"), fmt.Sprintf("[organizations.acme]\nremote = %q\n", webRemote)+gittest.Programs(t))
	}
	return checkout, remote, on
}

func createStory(t *testing.T, checkout, title string, more ...string) (stdout, stderr string) {
	t.Helper()
	stdout, stderr, status := runBuiltXP(t, checkout, append(append([]string{"create", "story"}, more...), "--iteration", "1", "--acceptance-criteria", "- [x] It works.", title)...)
	if status != 0 {
		t.Fatalf("xp create story: exit status %d, %s", status, stderr)
	}
	return stdout, stderr
}

func TestTwoHostsThatWriteOfflineEndWithTheSameRecords(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("here")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	on("there")
	if backlog := mustRun(t, checkout, "backlog"); !strings.Contains(backlog, "Iteration 1: First") {
		t.Errorf("xp backlog on a host with no records printed %q, want what the other has", backlog)
	}
	// As on a loaded machine, where the try that fails makes somebody wait, and xp then leaves the remote alone.
	for _, try := range []string{"fetch", "push"} {
		gittest.BeforeGit(t, try, func(call *standin.Call) standin.Then {
			if _, err := os.Stat(remote); err != nil {
				call.Sleep(time.Second)
			}
			return standin.GoOn
		})
	}
	back := gittest.TakeAway(t, remote)
	for n, name := range []string{"here", "there"} {
		on(name)
		stdout, stderr := createStory(t, checkout, "From "+name)
		if stdout != "Story 1 created in iteration 1.\n" || !strings.HasPrefix(stderr, "xp: 1 commit waits here to go to the remote: ") || strings.Count(stderr, "\n") != 1 {
			t.Errorf("host %d offline: printed %q and %q", n, stdout, stderr)
		}
	}
	_, stderr, status := runBuiltXP(t, checkout, "sync")
	if status != 1 || !strings.Contains(stderr, "xp sync: 1 commit waits here to go to the remote: ") {
		t.Errorf("xp sync offline: exit status %d, %q", status, stderr)
	}
	back()

	on("here")
	mustRun(t, checkout, "backlog")
	on("there")
	stdout, stderr, status := runBuiltXP(t, checkout, "backlog")

	link := `[0-9a-f]{7,} https://git\.example\.com/acme/records/commit/[0-9a-f]{40}`
	if want := regexp.MustCompile(`^xp: your story 1 is now 2, because another host created 1 \(project feature-a; there: commit ` + link + `; here: commit ` + link + `\)\n$`); !want.MatchString(stderr) || status != 0 {
		t.Errorf("xp backlog that renumbered: exit status %d, %q, want %s", status, stderr, want)
	}
	if !strings.Contains(stdout, "From here") || !strings.Contains(stdout, "From there") {
		t.Errorf("xp backlog printed %q, want both stories", stdout)
	}
	on("here")
	if synced := mustRun(t, checkout, "sync"); synced != "3 commits arrived from the remote\n" {
		t.Errorf("xp sync printed %q", synced)
	}
	if again := mustRun(t, checkout, "backlog"); again != stdout {
		t.Errorf("the two hosts show %q and %q", again, stdout)
	}
}

func TestRecordsCreatedBeforeTheRemoteWasNamedJoinItsDefaultBranchOfAnotherName(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("there")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	// As the remote of a host whose git, or whose service, named the branch of the records.
	gittest.Git(t, remote, "symbolic-ref", "HEAD", "refs/heads/main")
	gittest.Git(t, remote, "branch", "--move", "main", "master")
	on("here")
	if _, err := gitstore.New(filepath.Join(gittest.Home(), ".local/share/xp/acme"), "", "").Prepare(); err != nil {
		t.Fatal(err)
	}

	backlog := mustRun(t, checkout, "backlog")

	if !strings.Contains(backlog, "Iteration 1: First") {
		t.Errorf("xp backlog on a host with records on another branch printed %q, want what the remote has", backlog)
	}
	if synced := mustRun(t, checkout, "sync"); synced != "there was nothing to send and nothing new\n" {
		t.Errorf("xp sync after the join printed %q", synced)
	}
	if branches := strings.Fields(gittest.Git(t, remote, "for-each-ref", "--format=%(refname:short)", "refs/heads")); !slices.Equal(branches, []string{"master"}) {
		t.Errorf("the remote has the branches %v, want only master", branches)
	}
	if sent := gittest.Git(t, remote, "ls-tree", "--name-only", "master"); !strings.Contains(sent, ".pre-commit-config.yaml\n") {
		t.Errorf("the remote has %q, want also what this host had", sent)
	}
}

func TestTheAnswerForAProgramHoldsTheCommitsAndTheErrorOutputStaysEmpty(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("here")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	on("there")
	mustRun(t, checkout, "backlog")
	createStory(t, checkout, "From there")
	on("here")
	back := gittest.TakeAway(t, remote)
	stdout, stderr := createStory(t, checkout, "From here", "--output", "json")
	var offline struct {
		Number int
		Remote struct {
			Waiting int
			Notices []string
		}
	}
	if err := json.Unmarshal([]byte(stdout), &offline); err != nil || offline.Number != 1 || offline.Remote.Waiting != 1 || len(offline.Remote.Notices) != 1 || stderr != "" {
		t.Errorf("offline: %+v (%v) and %q, want what waits in the field remote", offline, err, stderr)
	}
	sheet, stderr, _ := runBuiltXP(t, checkout, "list", "items", "--output", "csv")
	if strings.Count(sheet, "\n") != 2 || !strings.HasPrefix(stderr, "xp: 1 commit waits here to go to the remote: ") {
		t.Errorf("xp list items --output csv offline printed %q and %q, want only the table, and what waits in the error output", sheet, stderr)
	}
	back()

	stdout, stderr, _ = runBuiltXP(t, checkout, "list", "items", "--output", "yaml")

	for _, want := range []string{"remote:\n", "from: 1\n", "to: 2\n", "commit: ", "url: https://git.example.com/acme/records/commit/"} {
		if !strings.Contains(stdout, want) || stderr != "" || strings.Contains(stdout, "\x1b") {
			t.Errorf("xp list items --output yaml printed %q and %q, want %q", stdout, stderr, want)
		}
	}
}

func TestInATerminalTheCommitIsALinkBehindItsShortName(t *testing.T) {
	t.Setenv("TERM", "xterm")
	checkout, remote, on := hosts(t)
	on("here")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	on("there")
	mustRun(t, checkout, "backlog")
	createStory(t, checkout, "From there")
	on("here")
	back := gittest.TakeAway(t, remote)
	createStory(t, checkout, "From here")
	back()

	seen, status := atATerminal(t, checkout, "", "sync")

	link := `\x1b\]8;;https://git\.example\.com/acme/records/commit/[0-9a-f]{40}\x1b\\[0-9a-f]{7,}\x1b\]8;;\x1b\\`
	if want := regexp.MustCompile(`there: commit ` + link + `; here: commit ` + link + `\)`); status != 0 || !want.MatchString(seen) {
		t.Errorf("xp sync in a terminal printed %q with exit status %d, want %s", seen, status, want)
	}
}

func TestAConflictIsSolvedInTheFilesBetweenTwoRunsOfSync(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("here")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("there")
	mustRun(t, checkout, "backlog")
	back := gittest.TakeAway(t, remote)
	for _, name := range []string{"there", "here"} {
		on(name)
		if _, stderr, status := runBuiltXP(t, checkout, "edit", "--title", name, "1"); status != 0 {
			t.Fatal(stderr)
		}
	}
	back()
	on("there")
	mustRun(t, checkout, "backlog")
	on("here")

	_, stderr, status := runBuiltXP(t, checkout, "backlog")
	if status != 0 || !strings.Contains(stderr, "story 1 of feature-a changed here and on another host") || !strings.Contains(stderr, "run xp sync") {
		t.Errorf("xp backlog with a conflict: exit status %d, %q", status, stderr)
	}
	file := recordPath("feature-a/stories/S001.md")
	opened, stderr, status := runBuiltXP(t, checkout, "sync")
	if status != 1 || !strings.Contains(opened, "a merge was opened") || !strings.HasSuffix(opened, "\n"+file+"\n") || stderr != "" {
		t.Errorf("xp sync that opened a merge: exit status %d, %q and %q, want 1 and the file to correct", status, opened, stderr)
	}
	if _, stderr, status := runBuiltXP(t, checkout, "sync"); status != 1 || !strings.Contains(stderr, file+" still has the marks of the conflict") {
		t.Errorf("xp sync with marks left: exit status %d, %q", status, stderr)
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, file, regexp.MustCompile(`(?s)<<<<<<< .*=======\n(.*)>>>>>>> another host\n`).ReplaceAllString(string(content), "$1"))
	if solved := mustRun(t, checkout, "sync"); !strings.Contains(solved, "the merge was concluded\n") || !strings.Contains(solved, "went to the remote\n") {
		t.Errorf("xp sync after the correction printed %q", solved)
	}
	if shown := mustRun(t, checkout, "show", "1"); !strings.HasPrefix(shown, "# Story 1: there\n") {
		t.Errorf("xp show printed %q, want the story as it was solved", shown)
	}
}

// fetchedLongAgo makes the next reading of the host go to the remote.
func fetchedLongAgo(t *testing.T) {
	t.Helper()
	if err := os.Remove(filepath.Join(gittest.Home(), ".local/share/xp/acme/.git/xp-exchange")); err != nil {
		t.Fatal(err)
	}
}

func TestAnEditIsMadeOverWhatThisHostHadAndKeepsWhatAnotherSentMeanwhile(t *testing.T) {
	const notes = "\n## Notes\n\nBy b.\n"
	for name, test := range map[string]struct {
		byB, byA []string
		// Of a.
		conflict bool
		kept     []string
	}{
		"the whole text": {
			byB: []string{"edit", "text", "--append", "--from", "theirs.md", "1"}, byA: []string{"edit", "text", "--from", "mine.md", "1"},
			kept: []string{"By a.", "## Notes\n\nBy b."},
		},
		"a section": {
			byB: []string{"edit", "--acceptance-criteria", "by b", "1"}, byA: []string{"edit", "--acceptance-criteria", "by a", "1"},
			conflict: true, kept: []string{"<<<<<<<", "by a", "by b"},
		},
		"in the editor": {
			byB: []string{"edit", "--acceptance-criteria", "by b", "1"}, byA: []string{"edit", "1"},
			conflict: true, kept: []string{"<<<<<<<", "by a", "by b"},
		},
		"the text in the editor": {
			byB: []string{"edit", "text", "--append", "--from", "theirs.md", "1"}, byA: []string{"edit", "text", "1"},
			kept: []string{"by a", "## Notes\n\nBy b."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			checkout, _, on := hosts(t)
			on("a")
			mustRun(t, checkout, "create", "project", "feature-a")
			mustRun(t, checkout, "create", "iteration", "First")
			createStory(t, checkout, "One")
			_, text := splitRecord(t, recordPath("feature-a/stories/S001.md"))
			mustWrite(t, filepath.Join(checkout, "mine.md"), strings.Replace(text, "It works.", "It works.\n\nBy a.", 1))
			mustWrite(t, filepath.Join(checkout, "theirs.md"), notes)
			on("b")
			mustRun(t, checkout, "backlog")
			mustRun(t, checkout, test.byB...)
			on("a")
			fetchedLongAgo(t)
			standInEditor(t, replaces(t, "", "It works.", "by a"))

			_, stderr, status := runBuiltXP(t, checkout, test.byA...)

			if status != 0 || strings.Contains(stderr, "run xp sync") != test.conflict {
				t.Errorf("xp %v: exit status %d, %q, want a conflict told: %v", test.byA, status, stderr, test.conflict)
			}
			if _, _, status := runBuiltXP(t, checkout, "sync"); (status == 1) != test.conflict {
				t.Errorf("xp sync: exit status %d, with a conflict: %v", status, test.conflict)
			}
			content := mustRead(t, recordPath("feature-a/stories/S001.md"))
			for _, part := range test.kept {
				if !strings.Contains(content, part) {
					t.Errorf("the story is\n%s\nwant %q in it", content, part)
				}
			}
		})
	}
}

func TestACommandThatWritesGoesToTheRemoteOnlyAfterItsWriteExceptToStartAnItem(t *testing.T) {
	checkout, _, on := hosts(t)
	on("a")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "iteration", "Third")
	createStory(t, checkout, "One")
	createStory(t, checkout, "Two")
	mustWrite(t, filepath.Join(checkout, "mine.md"), "\n## Acceptance criteria\n\nMine.\n")
	mustWrite(t, filepath.Join(checkout, "more.md"), "\n## More\n")
	called := filepath.Join(t.TempDir(), "called")
	for at, says := range map[string]string{"fetch": "fetch\n", "commit --quiet": "commit\n"} {
		gittest.BeforeGit(t, at, func(*standin.Call) standin.Then {
			if err := appendTo(called, says); err != nil {
				t.Error(err)
			}
			return standin.GoOn
		})
	}
	standInEditor(t, replaces(t, "", "works", "is edited"))
	for _, command := range [][]string{
		{"edit", "--title", "Other", "1"}, {"edit", "--points", "3", "1"}, {"edit", "1"}, {"edit", "text", "--append", "--from", "more.md", "1"},
		{"edit", "text", "--from", "mine.md", "2"}, {"edit", "text", "iteration", "--from", "mine.md", "1"},
		{"edit", "settings", "--mode", "user", "language"}, {"move", "--iteration", "2", "2"}, {"status", "1", "in_progress"}, {"status", "--take-over", "1", "in_progress"}, {"status", "1", "pending"}, {"delete", "1"}, {"recover", "1", "pending"},
		{"close", "iteration", "3"}, {"create", "iteration", "Fourth"}, {"create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Three"},
	} {
		fetchedLongAgo(t)
		if err := os.WriteFile(called, nil, 0o600); err != nil {
			t.Fatal(err)
		}

		if _, stderr, status := runBuiltXP(t, checkout, command...); status != 0 {
			t.Errorf("xp %v: exit status %d, %s", command, status, stderr)
		}

		want := "commit\nfetch\n"
		if slices.Contains(command, "in_progress") {
			want = "fetch\ncommit\n"
		}
		if got := mustRead(t, called); got != want {
			t.Errorf("xp %v called %q, want %q", command, got, want)
		}
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func appendTo(file, text string) error {
	end, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = end.WriteString(text)
	return errors.Join(err, end.Close())
}

func TestANumberThatAnInterruptedCommandChangedIsRefusedOnceWithTheNewOne(t *testing.T) {
	for name, at := range map[string]string{"while it joins": "update-ref -m xp: join HEAD", "while it sends": "push"} {
		t.Run(name, func(t *testing.T) {
			checkout, remote, on := hosts(t)
			on("laptop")
			mustRun(t, checkout, "create", "project", "feature-a")
			mustRun(t, checkout, "create", "iteration", "First")
			on("desk")
			mustRun(t, checkout, "backlog")
			back := gittest.TakeAway(t, remote)
			createStory(t, checkout, "From desk")
			back()
			on("laptop")
			createStory(t, checkout, "From laptop")
			on("desk")
			t.Run("interrupted", func(t *testing.T) {
				gittest.BeforeGit(t, at, interruptTheCaller(t))
				if _, _, status := runBuiltXP(t, checkout, "backlog"); status == 0 {
					t.Fatal("the command was not interrupted")
				}
			})

			_, stderr, status := runBuiltXP(t, checkout, "edit", "--title", "Other", "1")
			if status != 1 || !strings.Contains(stderr, "so nothing was changed") || !strings.Contains(stderr, "xp: your story 1 is now 2, because another host created 1") {
				t.Errorf("xp edit said %q with exit status %d, want it refused with the new number", stderr, status)
			}
			mustRun(t, checkout, "edit", "--title", "Other", "2")
		})
	}
}

func TestACreationWhoseExchangeBringsAnotherBacklogSaysHowToGoOn(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			checkout, remote, on := hosts(t)
			on("there")
			mustRun(t, checkout, "create", "project", "feature-a")
			gittest.Git(t, checkout, "remote", "set-url", "origin", "git@work-alias:acme/sample.git")
			on("here")
			gittest.AwayUntilTheNextCommit(t, remote)

			stdout, stderr, status := runXP(t, checkout, "create", "project", "--output", format, "feature-b")

			said := []string{strings.TrimPrefix(stderr, "xp: ")}
			if format == "json" {
				var project struct{ Remote struct{ Notices []string } }
				if err := json.Unmarshal([]byte(stdout), &project); err != nil {
					t.Fatal(err)
				}
				said = project.Remote.Notices
			}
			if status != 0 || len(said) != 1 || !strings.HasPrefix(said[0], `project "feature-a", in `) ||
				!strings.Contains(said[0], `belongs to example.com/acme/sample, and the origin of this repository is work-alias/acme/sample, where xp created "feature-b"`) {
				t.Errorf("exit status %d, printed %q, error output %q, want the project of the other host and the two addresses", status, stdout, stderr)
			}
			mustRun(t, checkout, "backlog")
		})
	}
}
