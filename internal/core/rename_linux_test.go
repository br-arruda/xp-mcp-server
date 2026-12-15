package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestWhereTheFilesystemHasNoRenameThatDoesNotReplaceTheRenameChecksFirstAndAnErrorNamesThePaths(t *testing.T) {
	for _, unsupported := range []unix.Errno{unix.EINVAL, unix.ENOSYS, unix.ENOTSUP} {
		t.Run(unsupported.Error(), func(t *testing.T) {
			t.Cleanup(func() { renameat2 = unix.Renameat2 })
			renameat2 = func(int, string, int, string, uint) error { return unsupported }
			folder := t.TempDir()
			from, free, taken := filepath.Join(folder, "from"), filepath.Join(folder, "free"), filepath.Join(folder, "taken")
			for _, path := range []string{from, taken} {
				if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			refused := renameNoReplace(from, taken)
			moved := renameNoReplace(from, free)

			if !errors.Is(refused, fs.ErrExist) || !strings.Contains(refused.Error(), taken) {
				t.Errorf("renameNoReplace() onto a file error = %v, want it refused naming %s", refused, taken)
			}
			if content, err := os.ReadFile(free); moved != nil || err != nil || string(content) != from {
				t.Errorf("renameNoReplace() onto no file error = %v, then %q (%v); want it moved", moved, content, err)
			}
		})
	}
}

func TestAFailedRenameNamesBothPaths(t *testing.T) {
	t.Cleanup(func() { renameat2 = unix.Renameat2 })
	renameat2 = func(int, string, int, string, uint) error { return unix.EACCES }

	err := renameNoReplace("/a/from", "/b/to")

	if want := "rename /a/from /b/to: permission denied"; err == nil || err.Error() != want {
		t.Errorf("renameNoReplace() error = %v, want %q", err, want)
	}
}
