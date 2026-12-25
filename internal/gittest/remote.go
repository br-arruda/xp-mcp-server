package gittest

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// homes are the folders that a test made the one of the user, each of a host that may share a remote with the others.
var homes = map[string]bool{}

// TakeAway takes the remote away from the hosts of the test, as when they are offline. What puts it back also ends the
// pause of each host: a try that fails on a loaded machine may take as long as one that made a person wait, and xp would
// then leave alone for a minute the remote that the test wants reached.
func TakeAway(t *testing.T, remote string) (back func()) {
	t.Helper()
	away := remote + ".away"
	if err := os.Rename(remote, away); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := os.Rename(away, remote); err != nil {
			t.Fatal(err)
		}
		for home := range homes {
			endThePause(t, filepath.Join(home, ".local", "share", "xp", ".git", "xp-exchange"))
		}
	}
}

// endThePause changes nothing else of what the last command left, so that the next one does what it does after a try
// that failed at once.
func endThePause(t *testing.T, state string) {
	t.Helper()
	const pause = "PausedUntil"
	content, err := os.ReadFile(state)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var left map[string]any
	if err = errors.Join(err, json.Unmarshal(content, &left)); err != nil {
		t.Fatal(err)
	}
	if _, found := left[pause]; !found {
		t.Fatalf("%s has no %s, which is what the test has to end: %s", state, pause, content)
	}
	left[pause] = time.Time{}
	if content, err = json.Marshal(left); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, content, 0o600); err != nil {
		t.Fatal(err)
	}
}
