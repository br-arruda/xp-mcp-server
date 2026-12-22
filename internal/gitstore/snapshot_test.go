package gitstore_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Spike: a fixture is built with git once per run of the package and copied for the tests after it, because each
// start of git costs about thirty times more on Windows than on Linux. Disposable, never for master.
var snapshots struct {
	sync.Mutex
	folders map[string]string
}

// fromSnapshot fills the folder with what build makes there. Only the first call of each name builds; the others
// copy what it left, with the folder of the first written as the folder of the copy wherever git kept it.
func fromSnapshot(t *testing.T, name, folder string, build func()) {
	t.Helper()
	snapshots.Lock()
	defer snapshots.Unlock()
	if snapshots.folders == nil {
		snapshots.folders = map[string]string{}
	}
	if made, found := snapshots.folders[name]; found {
		if err := copyTree(made, folder); err != nil {
			t.Fatal(err)
		}
		return
	}
	build()
	// The tests of a package share one folder of snapshots, which goes with the temporary folder of the run.
	kept, err := os.MkdirTemp("", "snapshot")
	if err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(kept, "made")
	if err := copyTree(folder, made); err != nil {
		t.Fatal(err)
	}
	// The copy says the folder where it was built, which each copy of it then replaces with its own.
	if err := os.WriteFile(filepath.Join(kept, "from"), []byte(folder), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshots.folders[name] = made
}

func copyTree(from, to string) error {
	builtAt, _ := os.ReadFile(filepath.Join(filepath.Dir(from), "from"))
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(from, path)
		target := filepath.Join(to, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Objects are compressed and name no folder.
		if len(builtAt) > 0 && !strings.Contains(filepath.ToSlash(relative), "/objects/") {
			content = withFolder(content, string(builtAt), to)
		}
		return os.WriteFile(target, content, info.Mode().Perm())
	})
}

// git writes a folder with / or with \, and escapes \ in its configuration.
func withFolder(content []byte, old, folder string) []byte {
	for _, form := range [][2]string{
		{old, folder},
		{strings.ReplaceAll(old, `\`, `\\`), strings.ReplaceAll(folder, `\`, `\\`)},
		{filepath.ToSlash(old), filepath.ToSlash(folder)},
	} {
		content = bytes.ReplaceAll(content, []byte(form[0]), []byte(form[1]))
	}
	return content
}
