package gitstore

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
)

// Write commits apart what is not committed in the records of the project, and then what plan answers from the files as
// they are. Plan is asked again when a file changes or another git commits meanwhile. Answer reads the files as the
// write left them, before another write.
//
// A write of the same project waits for all of this one. While the hooks run the others go on, so the records are looked
// at again after them.
func (s Store) Write(project string, plan func(fs.FS) (Change, error), answer func(fs.FS) error) error {
	if err := s.writeApart(project, plan, answer); err != nil {
		return err
	}
	s.clean()
	return nil
}

// Create is the Write of a project that is not there yet, which no other write goes beside, as with all that is not of
// one project.
func (s Store) Create(project string, plan func(fs.FS) (Change, error), answer func(fs.FS) error) error {
	s.project = project
	if err := s.locked(func(w writer) error { return w.writeAndAnswer(project, plan, answer) }); err != nil {
		return err
	}
	s.clean()
	return nil
}

func (s Store) writeApart(project string, plan func(fs.FS) (Change, error), answer func(fs.FS) error) (err error) {
	s.project = project
	s.turn = newAllowance(lockLimit)
	mine, err := s.takeAlone(s.ofProject(lockFile))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, letGo(mine)) }()
	w := s.writer()
	w.apart = &apart{lock: mine, folder: s.ofProject(checkFolder)}
	if err := os.RemoveAll(s.git(w.apart.folder)); err != nil {
		return err
	}
	act := func(w writer) error { return w.writeAndAnswer(project, plan, answer) }
	for range runsApart {
		err = w.underTheLock(act)
		asked, isAsked := errors.AsType[*question](err)
		if _, half := errors.AsType[halfUndone](err); half || !isAsked {
			return err
		}
		w.hooks = newAllowance(hooksLimit)
		corrected, err := w.askHooks(asked, w.apart.folder, mine)
		w.apart.answers = append(w.apart.answers, answered{asked, corrected, err})
	}
	w.apart.isOver = true
	w.hooks = newAllowance(hooksLimit)
	return w.underTheLock(act)
}

// runsApart is how many times the hooks run with the others going on. A write needs two when something was changed by
// hand before it, and two more for one save meanwhile. Who saves more often than that would have the write go on for
// ever, so the hooks then run under the lock of the records.
const runsApart = 4

// ofProject names what is of one project in the folder of git. Its path is not in the name, which would be too long, or
// one that a system does not allow.
func (s Store) ofProject(name string) string {
	sum := sha256.Sum256([]byte(path.Join(s.folder, s.project)))
	return fmt.Sprintf("%s-%x", name, sum[:8])
}

// apart is what a write has the hooks say with no lock but the one of its project, so that they keep nobody else waiting.
type apart struct {
	lock    *os.File
	folder  string
	answers []answered
	planned *planned
	// What was not answered yet is asked under the lock of the records.
	isOver bool
}

// question is what the hooks have to say before the write goes on. As an error it takes the write out of the lock of the
// records; the write is then done from its start, over what is there by then.
type question struct {
	files  []checked
	atRoot map[string][]byte
}

func (*question) Error() string { return "the hooks did not look at the change yet" }

func (q *question) is(other *question) bool {
	return maps.EqualFunc(q.atRoot, other.atRoot, bytes.Equal) && slices.EqualFunc(q.files, other.files, func(a, b checked) bool {
		return a.file == b.file && a.before.is(b.before) && a.after.is(b.after)
	})
}

type answered struct {
	*question
	corrected map[string][]byte
	err       error
}

// answerTo answers only what the hooks said of these very texts, so that what is recorded is what they saw.
func (a *apart) answerTo(asked *question) (known answered, isKnown bool) {
	for _, known := range a.answers {
		if known.is(asked) {
			return known, true
		}
	}
	return answered{}, false
}

// planned is a change that waits for the hooks, and what it was made from. The plan is not asked again for the same,
// because what it answers may have the time in it, and would never be what the hooks saw.
type planned struct {
	change Change
	seen   remembered
}

func (w writer) planFrom(plan func(fs.FS) (Change, error)) (Change, remembered, error) {
	if w.apart != nil {
		was := w.apart.planned
		w.apart.planned = nil
		if was != nil && was.seen.isStillThere() {
			return was.change, was.seen, nil
		}
	}
	seen := remembered{FS: os.DirFS(w.Path()), contents: map[string][]byte{}, others: map[string]string{}}
	change, err := plan(seen)
	return change, seen, err
}

// checkPlanned keeps the change for when the hooks have answered.
func (w writer) checkPlanned(change Change, whole Change, seen remembered) error {
	err := w.checkChange(change, seen.contents)
	if _, isAsked := errors.AsType[*question](err); isAsked {
		w.apart.planned = &planned{whole, seen}
	}
	return err
}

// removeLeftChecks takes out what a killed xp was checking, which may have what the hooks refuse. Of a check in course,
// the lock of its project is held.
func (w writer) removeLeftChecks() error {
	// Those of who has the lock of the records, which is this one now.
	if err := errors.Join(inuse.RemoveAll(w.git(checkFolder)), inuse.RemoveAll(w.git(commitFolder))); err != nil {
		return err
	}
	entries, err := os.ReadDir(w.git())
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if of, isCheck := strings.CutPrefix(entry.Name(), checkFolder); isCheck {
			w.removeUnlessInCourse(entry.Name(), lockFile+of)
		}
	}
	return nil
}

// What cannot be removed now, as while Windows still ends the hook of a killed xp, goes with a later write.
func (w writer) removeUnlessInCourse(check, lockOfProject string) {
	held, err := os.OpenFile(w.git(lockOfProject), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = held.Close() }()
	if lock.Try(held, lock.Alone) == nil {
		_ = os.RemoveAll(w.git(check))
	}
}
