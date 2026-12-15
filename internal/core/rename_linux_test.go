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

func TestATextIsReplacedOrRefusedAsUsualWhereTheFilesystemHasNoRenameThatDoesNotReplace(t *testing.T) {
	t.Cleanup(func() { renameat2 = unix.Renameat2 })
	renameat2 = func(int, string, int, string, uint) error { return unix.EINVAL }
	folder := t.TempDir()
	path := filepath.Join(folder, "14a.md")
	for file, content := range map[string]string{path: "Read.\n", path + ".previous": "Older.\n"} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := Text{Type: "story", Label: "14a", Path: path}

	stale := replaceText(text, []byte("Mine.\n"), versionOf([]byte("Other.\n")), false)
	staleFiles := filesIn(t, folder)
	written := replaceText(text, []byte("Mine.\n"), versionOf([]byte("Read.\n")), false)

	if stale == nil || !strings.Contains(stale.Error(), "changed since version") || written != nil {
		t.Errorf("replaceText() errors = %v and %v, want the stale one refused and the other written", stale, written)
	}
	if want := "14a.md=Read.\n|14a.md.previous=Older.\n"; staleFiles != want {
		t.Errorf("the files after the refusal are %q, want %q", staleFiles, want)
	}
	if got, want := filesIn(t, folder), "14a.md=Mine.\n|14a.md.previous=Read.\n"; got != want {
		t.Errorf("the files after the write are %q, want %q", got, want)
	}
}

func filesIn(t *testing.T, folder string) string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, entry.Name()+"="+string(content))
	}
	return strings.Join(files, "|")
}
