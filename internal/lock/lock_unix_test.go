//go:build unix

package lock_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
)

// An xp of an earlier release calls flock itself, on the same files and on the folders themselves, and runs
// beside this one: a server that an assistant started before the update.
func TestAnEarlierXPAndThisOneKeepEachOtherOut(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(t.TempDir(), "xp-lock")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	places := map[string]struct {
		path string
		open func(string) (*os.File, error)
	}{
		"a file":   {file, func(path string) (*os.File, error) { return os.OpenFile(path, os.O_RDWR, 0o600) }},
		"a folder": {folder, lock.OpenFolder},
	}
	for name, place := range places {
		t.Run(name, func(t *testing.T) {
			earlier, err := os.Open(place.path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = earlier.Close() }()
			mine, err := place.open(place.path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = mine.Close() }()
			if err := syscall.Flock(int(earlier.Fd()), syscall.LOCK_EX); err != nil {
				t.Fatal(err)
			}

			if err := lock.Try(mine, lock.Alone); !errors.Is(err, lock.ErrHeld) {
				t.Errorf("Try(Alone) while an earlier xp holds the lock = %v, want ErrHeld", err)
			}

			if err := syscall.Flock(int(earlier.Fd()), syscall.LOCK_UN); err != nil {
				t.Fatal(err)
			}
			if err := lock.Try(mine, lock.Alone); err != nil {
				t.Fatalf("Try(Alone) after the earlier xp freed the lock: %v", err)
			}
			if err := syscall.Flock(int(earlier.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
				t.Errorf("the flock of an earlier xp while this one holds the lock = %v, want EWOULDBLOCK", err)
			}
		})
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("the lock of a folder left %v in it (%v), want no file among those of the person", left, err)
	}
}
