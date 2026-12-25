package gitstore

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// holder is what a write leaves about itself in the file of the lock, for who waits for it.
type holder struct {
	Process          int
	Since            time.Time
	Command, Project string
}

func (h holder) String() string {
	return fmt.Sprintf("process %d (%s in %s)", h.Process, cmp.Or(h.Command, "xp"), h.Project)
}

// sign fails no write, since it only tells who waits for it. What a killed xp left there is written over.
func (s Store) sign(lock *os.File) {
	content, err := json.Marshal(holder{os.Getpid(), time.Now(), s.command, path.Join(s.folder, s.project)})
	if err == nil && lock.Truncate(0) == nil {
		_, _ = lock.WriteAt(content, 0)
	}
}

// Held refuses what waited for the lock of the records in vain.
type Held struct {
	root  string
	after time.Duration
	// It is nothing when the one that holds the lock did not say, as an xp of an earlier release.
	by      holder
	byEnded bool
}

func (s Store) heldAfter(wait time.Duration) Held {
	held := Held{root: s.root, after: wait}
	if content, err := os.ReadFile(s.git(lockFile)); err != nil || json.Unmarshal(content, &held.by) != nil || held.by.Process == 0 {
		held.by = holder{}
		return held
	}
	held.byEnded = !lives(held.by.Process)
	return held
}

func (h Held) who() string {
	if h.by.Process == 0 {
		return "another xp, or something that it started, holds the lock of the records in " + h.root
	}
	since := h.by.Since.Local().Format("2006-01-02 15:04")
	if h.byEnded {
		return fmt.Sprintf("%v, which took the lock of the records in %s at %s, ended, and what holds it now is "+
			"something that it started, such as a git or a hook, or an xp of an earlier release", h.by, h.root, since)
	}
	return fmt.Sprintf("%v has held the lock of the records in %s since %s", h.by, h.root, since)
}

func (h Held) Error() string {
	return fmt.Sprintf("%s, so nothing was done after a wait of %v; the lock goes away by itself when what holds it ends, "+
		"and no file has to be removed; try again then", h.who(), h.after)
}

// Met is what one command met of the writes of other processes of xp, by the root of the records.
type Met struct{ held map[string]Held }

// Notices say of each repository of records that was read as of its last commit, because another was writing in it.
func (m *Met) Notices() []string {
	var notices []string
	for _, root := range slices.Sorted(maps.Keys(m.held)) {
		notices = append(notices, "a write is in course in the records, so this is what was last committed, without what is being written "+
			"or was changed by hand since: "+m.held[root].who())
	}
	return notices
}

// Without it, the store is of what writes.
func (m *Met) limit(root string) time.Duration {
	if m == nil {
		return lockLimit
	}
	if _, waited := m.held[root]; waited {
		return 0
	}
	return readLimit
}

func (m *Met) keep(held Held) {
	if m == nil {
		return
	}
	if m.held == nil {
		m.held = map[string]Held{}
	}
	m.held[held.root] = held
}

func (m *Met) forget(root string) {
	if m != nil {
		delete(m.held, root)
	}
}

// Briefly answers the store for what only reads: it waits a short time for the lock, and once for all that shares what
// was met, and then reads what was last committed.
func (s Store) Briefly(met *Met) Store {
	s.met = met
	return s
}

// lastCommitted asks git for all the records at once, from a commit, which is whole whatever is in the folder.
func (s Store) lastCommitted() (fs.FS, error) {
	nothing := &zip.Reader{}
	if !s.Exists() {
		return nothing, nil
	}
	w := s.unlocked()
	tree, err := w.ask("rev-parse", "--verify", "--quiet", "HEAD:"+s.folder)
	if err != nil || tree == "" {
		return nothing, err
	}
	files, err := w.run(nil, "archive", "--format=zip", "-0", tree)
	if err != nil {
		return nil, err
	}
	return zip.NewReader(strings.NewReader(files), int64(len(files)))
}
