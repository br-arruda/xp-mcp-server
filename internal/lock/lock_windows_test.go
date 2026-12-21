package lock_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheLockOfAFolderIsAFileInsideItSinceWindowsLocksNoFolder(t *testing.T) {
	folder := t.TempDir()
	held := folderOpened(t, folder)

	if want := filepath.Join(folder, ".xp-lock"); held.Name() != want {
		t.Errorf("the lock of the folder is %s, want %s", held.Name(), want)
	}
	if info, err := os.Stat(held.Name()); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the lock of the folder is not a file: %v", err)
	}
}
