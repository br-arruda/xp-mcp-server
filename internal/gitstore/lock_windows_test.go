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

func TestOnWindowsAGitThatRunsIsNamedAndOnceItEndsTheLockItLeftIsTakenAway(t *testing.T) {
	store, root := sample(t)
	git, end := aGitAtWorkIn(t, root)
	gitstore.WaitForGitOnly(t, 300*time.Millisecond)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)

	refused := write(store, "change", story, before+"more\n")
	_, left := os.Stat(lock)
	if refused == nil || !strings.Contains(refused.Error(), fmt.Sprintf("git.exe (process %d)", git.Process.Pid)) || left != nil {
		t.Errorf("Write() while a git runs error = %v and the lock %v, want it refused naming git.exe %d and the lock left",
			refused, left, git.Process.Pid)
	}
	end()
	// The git of the PATH on Windows may still be ending the one that it ran.
	gitstore.WaitForGitOnly(t, time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")

	checkCommits(t, root, "change M "+story)
	checkStatus(t, root, "")
}
