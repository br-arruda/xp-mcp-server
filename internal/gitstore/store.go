// Package gitstore keeps the records in an ordinary git repository: the files a person sees are the
// ones that count, and every write of xp is one commit of the paths it changed.
package gitstore

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Store struct{ root, folder string }

// New takes the root of the repository and, inside it, the folder where the paths of the records start.
func New(root, folder string) Store {
	return Store{root: root, folder: folder}
}

// Change is what a write asks for; with neither a file nor a move, nothing is written.
type Change struct {
	Message string
	Move    *records.Move
	Files   []records.File
}

func (s Store) Path(parts ...string) string {
	return filepath.Join(append([]string{s.root, s.folder}, parts...)...)
}

func (s Store) git(parts ...string) string {
	return filepath.Join(append([]string{s.root, ".git"}, parts...)...)
}

// Read waits for the write in course, so that no read sees half of one.
func (s Store) Read(read func(fs.FS) error) error {
	lock, err := takeLock(s.git(lockFile), os.O_RDONLY, syscall.LOCK_SH)
	if errors.Is(err, fs.ErrNotExist) {
		return read(os.DirFS(s.Path()))
	}
	if err != nil {
		return err
	}
	return errors.Join(read(os.DirFS(s.Path())), lock.Close())
}

// Write commits apart what is not committed in the records of the project, and then what plan answers
// from the files as they are. Plan is asked again when a file changes or another git commits meanwhile.
func (s Store) Write(project string, plan func(fs.FS) (Change, error)) error {
	for _, folder := range []string{s.git(), s.Path()} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
	}
	lock, err := takeLock(s.git(lockFile), os.O_RDWR|os.O_CREATE, syscall.LOCK_EX)
	if err != nil {
		return err
	}
	w := writer{Store: s, lock: lock}
	for range 10 {
		if err = w.write(project, plan); !errors.Is(err, errChangedMeanwhile) && !lostRace(err) {
			break
		}
	}
	return errors.Join(err, lock.Close())
}

type writer struct {
	Store
	lock *os.File
}

var errChangedMeanwhile = errors.New("the records kept changing while they were being written, and nothing was changed; try again")

func (w writer) write(project string, plan func(fs.FS) (Change, error)) error {
	if err := w.waitForGit(); err != nil {
		return err
	}
	if err := w.initialize(); err != nil {
		return err
	}
	if err := w.refuseUnfinishedWork(); err != nil {
		return err
	}
	if err := w.commitWhatIsNot(project); err != nil {
		return err
	}
	seen := remembered{FS: os.DirFS(w.Path()), contents: map[string][]byte{}}
	change, err := plan(seen)
	if err != nil {
		return err
	}
	change.Files = slices.DeleteFunc(change.Files, func(file records.File) bool {
		before, existed := seen.contents[file.Path]
		return existed && bytes.Equal(before, file.Content)
	})
	if change.Move == nil && len(change.Files) == 0 {
		return nil
	}
	return w.apply(change, seen.contents)
}

// A commit would join a merge, or be lost with a commit that no branch holds.
func (w writer) refuseUnfinishedWork() error {
	head, err := os.ReadFile(w.git("HEAD"))
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(head), "ref: ") {
		return fmt.Errorf("the repository of the records, %s, is not on a branch, so nothing was changed; finish the rebase, or go back with git switch, and try again", w.root)
	}
	if _, err := os.Stat(w.git("MERGE_HEAD")); err == nil {
		return fmt.Errorf("there is a merge in course in the repository of the records, %s, so nothing was changed; finish or abort it, and try again", w.root)
	}
	return nil
}

func (w writer) commitWhatIsNot(project string) error {
	paths, err := w.notCommitted(project)
	if err != nil || len(paths) == 0 {
		return err
	}
	if err := w.runOn(paths, "add", "--force", "--all"); err != nil {
		return err
	}
	// What was only in the index, with the file as it was committed, is no change any more.
	if paths, err = w.notCommitted(project); err != nil || len(paths) == 0 {
		return err
	}
	return w.commit(paths, path.Join(w.folder, project)+": changed by hand, or by a command that was interrupted\n\n"+strings.Join(paths, "\n"))
}

func (w writer) notCommitted(project string) ([]string, error) {
	answer, err := w.run(nil, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--", project)
	if err != nil {
		return nil, err
	}
	var paths []string
	for entry := range strings.SplitSeq(strings.TrimSuffix(answer, "\x00"), "\x00") {
		if len(entry) < 4 {
			continue
		}
		if file := strings.TrimPrefix(entry[3:], w.folder+"/"); records.IsRecord(file) && !slices.Contains(paths, file) {
			paths = append(paths, file)
		}
	}
	return paths, nil
}

// Two commits of the same content in the same second would be the same commit, and a host could take
// the one of another for its own.
func (w writer) commit(paths []string, message string) error {
	return w.runOn(paths, "commit", "--quiet", "--only", "--cleanup=verbatim", "--message", message+"\n\nXp-Write: "+rand.Text())
}

func (w writer) apply(change Change, seen map[string][]byte) (err error) {
	var undo []func() error
	var paths, added []string
	defer func() {
		if err == nil {
			return
		}
		for _, step := range slices.Backward(undo) {
			err = errors.Join(err, step())
		}
		if len(added) > 0 {
			_ = w.runOn(paths, "reset", "--quiet")
		}
	}()
	if change.Move != nil {
		from, to := w.Path(change.Move.From), w.Path(change.Move.To)
		tracked, err := w.run(nil, "ls-files", "-z", "--", change.Move.From)
		if err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		undo = append(undo, func() error { return os.Rename(to, from) })
		for file := range strings.SplitSeq(strings.TrimSuffix(tracked, "\x00"), "\x00") {
			moved := change.Move.To + strings.TrimPrefix(file, change.Move.From)
			paths, added = append(paths, file, moved), append(added, moved)
			seen[moved] = seen[file]
		}
	}
	for _, file := range change.Files {
		before, existed := seen[file.Path]
		if err := w.replace(file, before, existed); err != nil {
			return err
		}
		undo = append(undo, func() error { return w.restore(file.Path, before, existed) })
		if !existed {
			added = append(added, file.Path)
		}
		if !slices.Contains(paths, file.Path) {
			paths = append(paths, file.Path)
		}
	}
	if len(added) > 0 {
		if err := w.runOn(added, "add", "--force"); err != nil {
			return err
		}
	}
	return w.commit(paths, change.Message)
}

// The last look at the file is right before the rename, so that what a person saved since it was
// read is not lost.
func (w writer) replace(file records.File, before []byte, existed bool) error {
	target := w.Path(file.Path)
	if _, err := os.Stat(filepath.Dir(target)); errors.Is(err, fs.ErrNotExist) {
		return w.createWithFolder(file)
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	written := w.git("xp-new")
	if err := errors.Join(os.RemoveAll(written), os.WriteFile(written, file.Content, 0o600), os.Chmod(written, mode)); err != nil {
		return err
	}
	now, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if existed != (err == nil) || !bytes.Equal(now, before) {
		return errChangedMeanwhile
	}
	return os.Rename(written, target)
}

// A folder without its file is a broken record, so a command that is killed must not leave one.
func (w writer) createWithFolder(file records.File) error {
	written := w.git("xp-new")
	if err := errors.Join(os.RemoveAll(written), os.Mkdir(written, 0o700)); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(written, path.Base(file.Path)), file.Content, 0o600); err != nil {
		return err
	}
	return os.Rename(written, w.Path(path.Dir(file.Path)))
}

func (w writer) restore(file string, before []byte, existed bool) error {
	if !existed {
		err := os.Remove(w.Path(file))
		// It goes only when it is empty, as when it was created for the file.
		_ = os.Remove(filepath.Dir(w.Path(file)))
		return err
	}
	return os.WriteFile(w.Path(file), before, 0o600)
}

type remembered struct {
	fs.FS
	contents map[string][]byte
}

func (r remembered) ReadFile(name string) ([]byte, error) {
	content, err := fs.ReadFile(r.FS, name)
	if err == nil {
		r.contents[name] = content
	}
	return content, err
}
