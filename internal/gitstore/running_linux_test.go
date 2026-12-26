package gitstore_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
)

func TestOnLinuxTheRefusalNamesOnlyTheGitThatWorksInTheRecordsAndWhoStartedIt(t *testing.T) {
	store, root := sample(t)
	here, _ := aGitAtWorkIn(t, root)
	elsewhere, _ := aGitAtWorkIn(t, t.TempDir())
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
