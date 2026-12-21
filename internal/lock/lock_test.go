package lock_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
)

func lockFileIn(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "xp-lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func opened(t *testing.T, path string, flags int) *os.File {
	t.Helper()
	file, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestALockTakenAloneKeepsEveryOtherOutUntilItIsFreed(t *testing.T) {
	path := lockFileIn(t)
	holder, other := opened(t, path, os.O_RDWR), opened(t, path, os.O_RDWR)
	if err := lock.Take(holder, lock.Alone); err != nil {
		t.Fatalf("Take(Alone) of a free lock: %v", err)
	}

	for name, mode := range map[string]lock.Mode{"Alone": lock.Alone, "Shared": lock.Shared} {
		if err := lock.Try(other, mode); !errors.Is(err, lock.ErrHeld) {
			t.Errorf("Try(%s) while another holds the lock alone = %v, want ErrHeld", name, err)
		}
	}

	if err := holder.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock.Try(other, lock.Alone); err != nil {
		t.Errorf("Try(Alone) after the holder closed its file: %v", err)
	}
}

func TestSharedLocksAreHeldTogetherAndKeepOutOneTakenAlone(t *testing.T) {
	path := lockFileIn(t)
	// Who reads the records opens the lock only to read.
	first, second, alone := opened(t, path, os.O_RDONLY), opened(t, path, os.O_RDONLY), opened(t, path, os.O_RDWR)
	if err := lock.Take(first, lock.Shared); err != nil {
		t.Fatalf("Take(Shared) of a free lock: %v", err)
	}

	if err := lock.Try(second, lock.Shared); err != nil {
		t.Errorf("Try(Shared) while another shares the lock: %v", err)
	}
	if err := lock.Try(alone, lock.Alone); !errors.Is(err, lock.ErrHeld) {
		t.Errorf("Try(Alone) while two share the lock = %v, want ErrHeld", err)
	}

	if err := errors.Join(first.Close(), second.Close()); err != nil {
		t.Fatal(err)
	}
	if err := lock.Try(alone, lock.Alone); err != nil {
		t.Errorf("Try(Alone) after both closed their files: %v", err)
	}
}

func TestAFileThatCannotBeLockedIsAnErrorAndNotALockHeld(t *testing.T) {
	closed := opened(t, lockFileIn(t), os.O_RDWR)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}

	for name, take := range map[string]func(*os.File, lock.Mode) error{"Take": lock.Take, "Try": lock.Try} {
		if err := take(closed, lock.Alone); err == nil || errors.Is(err, lock.ErrHeld) {
			t.Errorf("%s of a closed file = %v, want an error that is not ErrHeld", name, err)
		}
	}
}
