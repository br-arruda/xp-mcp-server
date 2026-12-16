package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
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
		home := filepath.Join(folder, name)
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		mustWrite(t, filepath.Join(home, ".config/xp/config.toml"), fmt.Sprintf("remote = %q\n", webRemote))
	}
	return checkout, remote, on
}

func away(t *testing.T, remote string) (back func()) {
	t.Helper()
	if err := os.Rename(remote, remote+".away"); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Rename(remote+".away", remote); err != nil {
			t.Fatal(err)
		}
	}
}

func createStory(t *testing.T, checkout, title string, more ...string) (stdout, stderr string) {
	t.Helper()
	stdout, stderr, status := runBuiltXP(t, checkout, append(append([]string{"create", "story"}, more...), "--iteration", "1", "--acceptance-criteria", "It works.", title)...)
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
	back := away(t, remote)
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

func TestTheAnswerForAProgramHoldsTheCommitsAndTheErrorOutputStaysEmpty(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("here")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	on("there")
	mustRun(t, checkout, "backlog")
	createStory(t, checkout, "From there")
	on("here")
	back := away(t, remote)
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
	back()

	stdout, stderr, _ = runBuiltXP(t, checkout, "list", "items", "--output", "yaml")

	for _, want := range []string{"remote:\n", "from: 1\n", "to: 2\n", "commit: ", "url: https://git.example.com/acme/records/commit/"} {
		if !strings.Contains(stdout, want) || stderr != "" || strings.Contains(stdout, "\x1b") {
			t.Errorf("xp list items --output yaml printed %q and %q, want %q", stdout, stderr, want)
		}
	}
}

func TestInATerminalTheCommitIsALinkBehindItsShortName(t *testing.T) {
	script, err := exec.LookPath("script")
	if err != nil || exec.Command(script, "--version").Run() != nil {
		t.Skip("there is no script of util-linux to give a terminal")
	}
	t.Setenv("TERM", "xterm")
	checkout, remote, on := hosts(t)
	on("here")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	on("there")
	mustRun(t, checkout, "backlog")
	createStory(t, checkout, "From there")
	on("here")
	back := away(t, remote)
	createStory(t, checkout, "From here")
	back()

	cmd := exec.Command(script, "--quiet", "--return", "--command", binary+" sync", os.DevNull)
	cmd.Dir = checkout
	output, err := cmd.CombinedOutput()

	link := `\x1b\]8;;https://git\.example\.com/acme/records/commit/[0-9a-f]{40}\x1b\\[0-9a-f]{7,}\x1b\]8;;\x1b\\`
	if want := regexp.MustCompile(`there: commit ` + link + `; here: commit ` + link + `\)`); err != nil || !want.Match(output) {
		t.Errorf("xp sync in a terminal printed %q (%v), want %s", output, err, want)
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
	back := away(t, remote)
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
	file := recordPath("feature-a/it01/S001.md")
	if opened := mustRun(t, checkout, "sync"); !strings.Contains(opened, "a merge was opened") || !strings.HasSuffix(opened, "\n"+file+"\n") {
		t.Errorf("xp sync printed %q, want the file to correct", opened)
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
	if shown := mustRun(t, checkout, "show", "1"); !strings.HasPrefix(shown, "Story 1: there\n") {
		t.Errorf("xp show printed %q, want the story as it was solved", shown)
	}
}
