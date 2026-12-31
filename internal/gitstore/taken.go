package gitstore

import (
	"errors"
	"os"
	"path"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
)

const commitFolder = "xp-commit"

// taking answers the writer whose commits have these very texts of the files, named from the root, which are what the
// hooks saw. Git reads a file by itself when it adds and commits it, and a person may save it right before that, so it
// reads them in a folder apart, where nobody saves. A file with no mode is gone.
func (w writer) taking(files map[string]content) (taker writer, done func(), err error) {
	nothing := func() {}
	if !w.checks {
		return w, nothing, nil
	}
	for _, c := range files {
		// Git asks the repository in the folder for its commit.
		if c.mode == submodule {
			return w, nothing, nil
		}
	}
	apart := w
	apart.root, apart.folder = w.git(commitFolder), ""
	// What stays there when it cannot be removed is what the hooks let through, and the next commit removes it.
	done = func() { _ = os.RemoveAll(apart.root) }
	defer func() {
		if err != nil {
			done()
		}
	}()
	// Git is started in the folder of the records.
	if err := errors.Join(inuse.RemoveAll(apart.root), inuse.Refused(apart.root, os.MkdirAll(apart.Path(w.folder), 0o700))); err != nil {
		return w, nothing, err
	}
	for file, c := range files {
		if err := apart.lay(file, c); err != nil {
			return w, done, err
		}
		if err := w.layAttributes(apart, file, files); err != nil {
			return w, done, err
		}
	}
	w.takesFrom = apart.root
	return w, done, nil
}

func (w writer) lay(file string, c content) error {
	if !c.isFile() {
		return nil
	}
	target := w.Path(file)
	if err := errors.Join(os.MkdirAll(w.Path(path.Dir(file)), 0o700), w.create(target, target, c)); err != nil || c.mode == link {
		return inuse.Refused(target, err)
	}
	// The index keeps the time, and by one that no file in the records has git compares what is there with what it took.
	return os.Chtimes(target, time.Unix(1, 0), time.Unix(1, 0))
}

// Git obeys the attributes that are in the folders above a file also when they are in no commit.
func (w writer) layAttributes(apart writer, file string, files map[string]content) error {
	for folder := path.Dir(file); ; folder = path.Dir(folder) {
		attributes := path.Join(folder, ".gitattributes")
		if _, isTaken := files[attributes]; !isTaken {
			there, err := w.whole().look(attributes)
			if err != nil {
				return err
			}
			if strings.HasPrefix(there.mode, "100") {
				if err := apart.lay(attributes, there); err != nil {
					return err
				}
			}
		}
		if folder == "." {
			return nil
		}
	}
}
