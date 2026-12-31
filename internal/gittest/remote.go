package gittest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// homes are the folders that a test made the one of the user, each of a host that may share a remote with the others.
var homes = map[string]bool{}

// TakeAway takes the remote away from the hosts of the test, as when they are offline. What puts it back also ends the
// pause of each host: a try that fails on a loaded machine may take as long as one that made a person wait, and xp would
// then leave alone for a minute the remote that the test wants reached.
func TakeAway(t *testing.T, remote string) (back func()) {
	t.Helper()
	away := remote + ".away"
	move(t, remote, away)
	return func() {
		t.Helper()
		move(t, away, remote)
		for home := range homes {
			endThePause(t, filepath.Join(home, ".local", "share", "xp", "acme", ".git", "xp-exchange"))
		}
	}
}

func move(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

var pausedUntil = regexp.MustCompile(`"PausedUntil":"[^"]*"`)

// endThePause changes nothing else of what the last command left, so that the next one does what it does after a try
// that failed at once.
func endThePause(t *testing.T, state string) {
	t.Helper()
	content, err := os.ReadFile(state)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if !pausedUntil.Match(content) {
		t.Fatalf("%s has no pause for the test to end: %q (%v)", state, content, err)
	}
	WriteFile(t, state, pausedUntil.ReplaceAllString(string(content), `"PausedUntil":"0001-01-01T00:00:00Z"`))
}

// AwayUntilTheNextCommit takes the remote away until this host commits, as when the network comes back in the middle of
// a command.
func AwayUntilTheNextCommit(t *testing.T, remote string) {
	t.Helper()
	back := TakeAway(t, remote)
	var once sync.Once
	BeforeGit(t, "commit --quiet", func(*standin.Call) standin.Then {
		once.Do(back)
		return standin.GoOn
	})
}
