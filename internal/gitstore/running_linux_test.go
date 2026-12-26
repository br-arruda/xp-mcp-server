package gitstore_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestOnLinuxTheRefusalNamesOnlyTheGitThatWorksInTheRecordsAndWhoStartedIt(t *testing.T) {
	store, root := sample(t)
	here, _ := aGitAtWorkIn(t, root)
	elsewhere, _ := aGitAtWorkIn(t, gittest.NewCheckout(t, "https://example.com/acme/other.git"))
	gitstore.WaitForGitOnly(t, 0)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)

	err := write(store, "change", story, before+"more\n")

	starts := fmt.Sprintf("another git is at work in %s and holds %s, so nothing was changed: git (process %d), started by ", root, lock, here.Process.Pid)
	ends := fmt.Sprintf(" (process %d). To go on, let it finish, such as a commit that waits in an editor, or end it, and try again", os.Getpid())
	if err == nil || !strings.HasPrefix(err.Error(), starts) || !strings.HasSuffix(err.Error(), ends) {
		t.Errorf("Write() error = %v, want %q, the name of this test and %q", err, starts, ends)
	} else if strings.Contains(err.Error(), fmt.Sprintf("process %d)", elsewhere.Process.Pid)) {
		t.Errorf("Write() error = %v, want nothing of the git that works elsewhere", err)
	}
	if _, left := os.Stat(lock); left != nil {
		t.Errorf("the lock is gone (%v), want it left to the git that works", left)
	}
}

func TestOnLinuxAGitThatEndsAtTheLimitLeavesItsLockToBeTakenAway(t *testing.T) {
	store, root := sample(t)
	git, _ := aGitAtWorkIn(t, root)
	gitstore.RunningUntilAsked(t, uint32(git.Process.Pid), "git", 1)
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")

	checkCommits(t, root, "change M "+story)
}

// /proc hides where the git of another user works, and its lock may be the only sign of it.
func TestOnLinuxALockThatWasJustTakenIsLeftAlsoWhenItsGitIsNotFound(t *testing.T) {
	store, root := sample(t)
	gitstore.WaitForGitOnly(t, 0)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, 0)

	err := write(store, "change", story, before+"more\n")

	if err == nil || !strings.Contains(err.Error(), "holds "+lock) || !strings.Contains(err.Error(), "so nothing was changed; try again") {
		t.Errorf("Write() error = %v, want it refused with the lock named", err)
	}
	if _, left := os.Stat(lock); left != nil {
		t.Errorf("the lock is gone (%v), want it left", left)
	}
}

func TestOnLinuxAGitThatEndedAndWasNotWaitedForKeepsNoLock(t *testing.T) {
	store, root := sample(t)
	git := exec.Command("git", "--version")
	git.Dir = root
	if err := git.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = git.Wait() })
	stat := fmt.Sprintf("/proc/%d/stat", git.Process.Pid)
	for until := time.Now().Add(10 * time.Second); !strings.Contains(contentOf(t, stat), "(git) Z "); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("%s has %q, want a git that ended", stat, contentOf(t, stat))
		}
	}
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")
}

func TestOnLinuxAGitThatWorksInAFolderWhoseNameOnlyStartsOrEndsAsTheRecordsIsNotOfThem(t *testing.T) {
	const root = "/home/a/records"
	for text, isOf := range map[string]bool{
		"git\x00-C\x00" + root + "\x00status":                            true,
		"git\x00--git-dir=" + root + "/.git\x00status":                   true,
		"git\x00-c\x00core.worktree='" + root + "'":                      true,
		"git\x00-C\x00" + root + "-old\x00status":                        false,
		"git\x00-C\x00" + root + ".bak/x\x00status":                      false,
		"git\x00-C\x00" + root + "2":                                     false,
		"git\x00-C\x00/mnt/copy" + root + "\x00status":                   false,
		"git\x00-C\x00" + root + "-old\x00--git-dir\x00" + root + "\x00": true,
	} {
		if got := gitstore.Names(text, root); got != isOf {
			t.Errorf("%q names %s: %v, want %v", text, root, got, isOf)
		}
	}
}

func TestOnLinuxTheGitOfAFolderWhoseNameStartsAsTheRecordsKeepsNoLock(t *testing.T) {
	store, root := sample(t)
	beside := root + "-old"
	gittest.Git(t, filepath.Dir(root), "init", "--quiet", beside)
	git := exec.Command("git", "-C", beside, "cat-file", "--batch")
	putToWork(t, git)
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")
}

// The variables of a process are in its memory, and may hold a secret.
func TestOnLinuxTheVariablesOfAGitAreNotReadToKnowWhereItWorks(t *testing.T) {
	store, root := sample(t)
	git := exec.Command("git", "cat-file", "--batch")
	git.Dir, git.Env = t.TempDir(), append(os.Environ(), "GIT_DIR="+filepath.Join(root, ".git"))
	putToWork(t, git)
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	if err := write(store, "change", story, before+"more\n"); err != nil {
		t.Errorf("Write() error = %v, want the git that only a variable ties to the records not found", err)
	}
}

func TestOnLinuxAGitThatTheHooksOfAnotherProjectStartedKeepsNoLockOfTheRecords(t *testing.T) {
	store, root, preCommit := twoProjects(t)
	inTheHooks, done := make(chan string), make(chan struct{})
	goOn := sync.OnceFunc(func() { close(done) })
	// A test that fails before its end would wait for the hooks for ever.
	t.Cleanup(goOn)
	inTheFirstHooks(t, preCommit, func(call *standin.Call) {
		inTheHooks <- call.Dir
		<-done
	})
	ofOther := make(chan error, 1)
	go func() { ofOther <- writeIn(store, "other", "other", storyOfOther, before+"other\n") }()
	// By its folder, and by its arguments alone.
	check := <-inTheHooks
	aGitAtWorkIn(t, check)
	elsewhere := exec.Command("git", "-C", check, "cat-file", "--batch")
	elsewhere.Dir = t.TempDir()
	putToWork(t, elsewhere)
	gitstore.WaitForGitOnly(t, 0)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)

	err := write(store.WithHooks(false), "change", story, before+"more\n")

	if err != nil {
		t.Errorf("Write() error = %v, want the lock that a killed git left taken away", err)
	}
	goOn()
	if err := <-ofOther; err != nil {
		t.Errorf("the write whose hooks ran: %v", err)
	}
	checkCommits(t, root, "other M "+storyOfOther, "change M "+story)
}
