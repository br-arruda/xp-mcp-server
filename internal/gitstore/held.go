package gitstore

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/records"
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

// Held refuses what waited for a lock in vain.
type Held struct {
	root string
	// What the lock is of.
	of    string
	after time.Duration
	// It is nothing when the one that holds the lock did not say, as an xp of an earlier release.
	by      holder
	byEnded bool
}

func (s Store) heldAfter(file string, wait time.Duration) Held {
	held := Held{root: s.root, of: "the records", after: wait}
	if file != lockFile {
		held.of = "the project " + path.Join(s.folder, s.project)
	}
	if content, err := os.ReadFile(s.git(file)); err != nil || json.Unmarshal(content, &held.by) != nil || held.by.Process == 0 {
		held.by = holder{}
		return held
	}
	held.byEnded = !lives(held.by.Process)
	return held
}

func (h Held) who() string {
	if h.by.Process == 0 {
		return fmt.Sprintf("another xp, or something that it started, holds the lock of %s in %s", h.of, h.root)
	}
	since := h.by.Since.Local().Format("2006-01-02 15:04")
	if h.byEnded {
		return fmt.Sprintf("%v, which took the lock of %s in %s at %s, ended, and what holds it now is "+
			"something that it started, such as a git or a hook, or an xp of an earlier release", h.by, h.of, h.root, since)
	}
	return fmt.Sprintf("%v has held the lock of %s in %s since %s", h.by, h.of, h.root, since)
}

func (h Held) Error() string {
	return fmt.Sprintf("%s, so what was asked was not done after a wait of %v; the lock goes away by itself when what holds it ends, "+
		"and no file has to be removed; try again then", h.who(), h.after)
}

// Met is what one command met of the writes of other processes of xp, by the root of the records.
type Met struct {
	held map[string]Held
	// What was read, by the root of the records and its commit, so that a write in between is seen.
	read map[[2]string]fs.FS
}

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

// committed has the files of a commit as git holds them, whatever their attributes say. The text of the records and
// where the links lead are there from the start, and git is asked for another file when it is opened.
type committed struct {
	writer
	entries entries
	files   fstest.MapFS
}

func (s Store) lastCommitted() (fs.FS, error) {
	nothing := fstest.MapFS{}
	if !s.Exists() {
		return nothing, nil
	}
	w := s.unlocked()
	commit, err := w.ask("rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil || commit == "" {
		return nothing, err
	}
	key := [2]string{s.root, commit}
	if read, isRead := s.met.read[key]; isRead {
		return read, nil
	}
	entries, err := w.entriesOf(commit)
	if err != nil {
		return nil, err
	}
	c := committed{w, entries, fstest.MapFS{}}
	var first, objects []string
	for file, entry := range entries {
		mode, object, _ := strings.Cut(entry, " ")
		c.files[file] = &fstest.MapFile{Mode: modes[mode]}
		record, isHere := strings.CutPrefix(file, s.folder+"/")
		if mode == link || isHere && records.RecordOf(record) != "" && !records.IsCode(record) {
			first, objects = append(first, file), append(objects, object)
		}
	}
	texts, err := w.contents(objects)
	if err != nil {
		return nil, err
	}
	for n, file := range first {
		c.files[file].Data = texts[n]
	}
	read, err := fs.Sub(c, s.folder)
	if err != nil {
		return nil, err
	}
	if s.met.read == nil {
		s.met.read = map[[2]string]fs.FS{}
	}
	s.met.read[key] = read
	return read, nil
}

var modes = map[string]fs.FileMode{link: fs.ModeSymlink, submodule: fs.ModeDir}

// Open follows a link inside the commit. What leads out of it, or nowhere, answers as it does in the folder, since no
// write of xp changes what is there.
func (c committed) Open(name string) (fs.File, error) {
	place := c.follow(name)
	file, isFile := c.files[place]
	if isFile && file.Mode.IsRegular() && file.Data == nil {
		_, object, _ := strings.Cut(c.entries[place], " ")
		texts, err := c.contents([]string{object})
		if err != nil {
			return nil, err
		}
		return fstest.MapFS{place: {Data: texts[0]}}.Open(place)
	}
	opened, err := c.files.Open(place)
	if err != nil && place != name {
		return os.DirFS(c.root).Open(name)
	}
	return opened, err
}

// follow answers where the links of a path lead, and nothing for one that leads out by the root of the system or to
// itself, which the map would follow for ever.
func (c committed) follow(name string) string {
	for range 40 {
		link := c.linkIn(name)
		if link == "" {
			return name
		}
		target := string(c.files[link].Data)
		if path.IsAbs(target) {
			return ""
		}
		name = path.Join(path.Dir(link), target, strings.TrimPrefix(name, link))
	}
	return ""
}

func (c committed) linkIn(name string) string {
	for n, letter := range name + "/" {
		if file := c.files[name[:n]]; letter == '/' && file != nil && file.Mode == fs.ModeSymlink {
			return name[:n]
		}
	}
	return ""
}
