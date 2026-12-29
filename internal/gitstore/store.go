// Package gitstore keeps the records in an ordinary git repository: the files a person sees are the
// ones that count, and every write of xp is one commit of the paths it changed.
package gitstore

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

type Store struct {
	root, folder, remote string
	checks               bool
	// What is told to who waits for the lock.
	command, project string
	// It goes in the file of the model when a change by hand raises it.
	release string
	// What is left of the time that a write waits, at all the locks that it takes.
	turn *allowance
	// It is there only for what reads briefly.
	met *Met
}

// New takes the root of the repository, the folder in it where the paths of the records start, and the
// address that its origin must have; with an empty one, the remotes are left alone.
func New(root, folder, remote string) Store {
	return Store{root: root, folder: folder, remote: remote}
}

// Doing names the command, or the tool of the server, that the store is for.
func (s Store) Doing(command string) Store {
	s.command = command
	return s
}

// OfRelease names the release of this xp, which a development build does not have.
func (s Store) OfRelease(release string) Store {
	s.release = release
	return s
}

// WithHooks answers the store whose commits go through the hooks of the records, or not.
func (s Store) WithHooks(accepted bool) Store {
	s.checks = accepted
	return s
}

// Change is what a write asks for, and it is done in this order: the files and what is removed are where the
// moves leave them. With none of the three, nothing is written.
type Change struct {
	Message string
	Moves   []records.Move
	// What is removed has to be read by the plan, as what is replaced.
	Removed []string
	Files   []records.File
	// The model of the records that what is written uses; a later one than theirs is written in the same commit.
	Model records.ModelMark
}

// Paths answers every one that the change writes, moves or removes.
func (c Change) Paths() []string {
	var paths []string
	for _, move := range c.Moves {
		paths = append(paths, move.From, move.To)
	}
	return append(paths, c.written()...)
}

func (c Change) written() []string {
	paths := slices.Clone(c.Removed)
	for _, file := range c.Files {
		paths = append(paths, file.Path)
	}
	return paths
}

// The file that holds the text now, when the change also moves it.
func (c Change) sourceOf(file string) string {
	for _, move := range c.Moves {
		if inPath(file, move.To) {
			return move.From + strings.TrimPrefix(file, move.To)
		}
	}
	return file
}

func inPath(file, place string) bool { return strings.HasPrefix(file+"/", place+"/") }

func (s Store) Path(parts ...string) string {
	return filepath.Join(append([]string{s.root, s.folder}, parts...)...)
}

func (s Store) git(parts ...string) string {
	return filepath.Join(append([]string{s.root, ".git"}, parts...)...)
}

// Read waits for the write in course, so that no read sees half of one.
func (s Store) Read(read func(fs.FS) error) error {
	free, err := s.lockToRead()
	if _, isHeld := errors.AsType[Held](err); isHeld && s.met != nil {
		committed, err := s.lastCommitted()
		if err != nil {
			return err
		}
		return read(committed)
	}
	if err != nil {
		return err
	}
	return errors.Join(read(os.DirFS(s.Path())), free())
}

func (s Store) lockToRead() (free func() error, err error) {
	if _, err := os.Stat(s.git(joinFile)); err == nil {
		if err := s.locked(writer.open); err != nil {
			return nil, err
		}
	}
	held, err := s.takeLock(lockFile, os.O_RDONLY, lock.Shared)
	if errors.Is(err, fs.ErrNotExist) {
		return func() error { return nil }, nil
	}
	return held.Close, err
}

// writeAndAnswer makes the folder of the records before the write, and takes it out again when nothing is written.
func (w writer) writeAndAnswer(project string, plan func(fs.FS) (Change, error), answer func(fs.FS) error) (err error) {
	created, err := w.makeFolders(w.Path())
	defer func() {
		if err != nil {
			if failed := removeFolders(created); failed != nil {
				err = errors.Join(err, halfUndone{failed})
			}
		}
	}()
	if err != nil {
		return err
	}
	if err := w.write(project, plan); err != nil {
		return err
	}
	return answer(os.DirFS(w.Path()))
}

// locked is for what is not of one project alone. It keeps every write out.
func (s Store) locked(act func(writer) error) error { return s.writer().underTheLock(act) }

func (s Store) writer() writer {
	return writer{Store: s, hooks: newAllowance(hooksLimit), ignored: map[string]bool{}, sight: &sight{}}
}

// underTheLock does it again when a file changes or another git commits meanwhile.
func (w writer) underTheLock(act func(writer) error) error {
	held, err := w.takeAlone(lockFile)
	if err != nil {
		return err
	}
	w.lock = held
	waited := false
	for range 10 {
		err = act(w)
		// Each wait for a file that another program has open holds the lock, so a second one is the last.
		_, _, inUse := inuse.Stopped(err)
		if _, half := errors.AsType[halfUndone](err); half || !errors.Is(err, errChangedMeanwhile) && !lostRace(err) || inUse && waited {
			break
		}
		waited = waited || inUse
	}
	return errors.Join(err, letGo(held))
}

type writer struct {
	Store
	lock *os.File
	// What is left for the hooks to run, whatever they check and however many times.
	hooks *allowance
	// The records that the person ignores and that the write changes; the others stay ignored.
	ignored map[string]bool
	sight   *sight
	// Nothing in this repository outlasts the command.
	isThrownAway bool
	// Where git takes what goes in a commit from, when it is not the folder of the records.
	takesFrom string
	// Without it, the hooks run under the lock of the records.
	apart *apart
}

// sight is what one git status said of the whole repository. Until xp changes something in it, it answers for each
// step that would ask git about a part of it: each start of git costs tens of milliseconds on Windows.
type sight struct {
	entries []uncommitted
	holds   bool
}

// lookAtAll asks git once for what the steps up to the plan would ask it apart. Matching is the only way of showing
// what git ignores that does not go into a folder that it ignores whole.
func (w writer) lookAtAll() error {
	entries, err := w.whole().status("--ignored=matching")
	if err != nil {
		return err
	}
	*w.sight = sight{entries: entries, holds: true}
	return nil
}

func (w writer) sees() bool { return w.sight != nil && w.sight.holds }

func (w writer) lookAgain() {
	if w.sight != nil {
		w.sight.holds = false
	}
}

// seenIn answers what git status --ignored=matching -- places says, from the folder of the writer; with no place, of
// all of it.
func (w writer) seenIn(places ...string) ([]uncommitted, error) {
	if !w.sees() {
		args := []string{"--ignored=matching"}
		if len(places) > 0 {
			args = append(append(args, "--"), places...)
		}
		return w.status(args...)
	}
	var seen []uncommitted
	for _, entry := range w.sight.entries {
		file, inFolder := entry.file, w.folder == ""
		if !inFolder {
			file, inFolder = strings.CutPrefix(file, w.folder+"/")
		}
		if inFolder && (len(places) == 0 || slices.ContainsFunc(places, func(place string) bool { return inPath(file, place) })) {
			entry.file = file
			seen = append(seen, entry)
		}
	}
	return seen, nil
}

// removedFromIndex answers what git diff --cached --diff-filter=D --relative -- places says, from the folder of the
// writer.
func (w writer) removedFromIndex(places ...string) ([]string, error) {
	if !w.sees() {
		answer, err := w.run(nil, append([]string{"diff", "--cached", "--name-only", "--diff-filter=D", "--no-renames", "--relative", "-z", "--"}, places...)...)
		return split(answer), err
	}
	seen, err := w.seenIn(places...)
	var removed []string
	for _, entry := range seen {
		if entry.code[0] == 'D' && !entry.unmerged() {
			removed = append(removed, entry.file)
		}
	}
	return removed, err
}

var errChangedMeanwhile = errors.New("the records kept changing while they were being written, and nothing was changed; try again")

// open makes the repository ready, also after a command that was killed.
func (w writer) open() error {
	w = w.whole()
	if err := w.waitForGit(); err != nil {
		return err
	}
	if err := w.removeLeftChecks(); err != nil {
		return err
	}
	created, err := w.initialize()
	if err != nil {
		return err
	}
	if err := w.leaveToTell(Notices{Created: created}); err != nil {
		return err
	}
	if err := w.setOrigin(); err != nil {
		return err
	}
	if err := w.finishJoin(); err != nil {
		return err
	}
	return w.whole().finishMerge()
}

func (w writer) write(project string, plan func(fs.FS) (Change, error)) error {
	if err := w.open(); err != nil {
		return err
	}
	defer w.lookAgain()
	if err := w.lookAtAll(); err != nil {
		return err
	}
	if err := w.refuseUnfinishedWork(); err != nil {
		return err
	}
	if err := w.refuseLaterModel(); err != nil {
		return err
	}
	if _, err := w.bringUpToDate(); err != nil {
		return err
	}
	if err := w.RefuseOtherHooks(); err != nil {
		return err
	}
	if err := w.commitRoot(); err != nil {
		return err
	}
	waiting, err := w.commitWhatIsNot(project)
	// A person may change the files while the plan reads them, which only a new look sees.
	w.lookAgain()
	if err != nil {
		return err
	}
	planned, seen, err := w.planFrom(plan)
	if err != nil {
		return err
	}
	change := planned
	inIndex, err := w.modesOf(change, seen.contents)
	if err != nil {
		return err
	}
	can, err := w.executables(change, inIndex)
	if err != nil {
		return err
	}
	change.Files = slices.DeleteFunc(slices.Clone(change.Files), func(file records.File) bool {
		before, existed := seen.contents[file.Path]
		return existed && bytes.Equal(before, file.Content) && (file.Executable == nil || *file.Executable == can[file.Path])
	})
	// Only what the write changes would be written over.
	if err := w.refuseOverLink(change, inIndex); err != nil {
		return err
	}
	if len(change.Moves)+len(change.Removed)+len(change.Files) == 0 {
		return nil
	}
	if err := w.refuseInsideAnother(change); err != nil {
		return err
	}
	if err := w.refuseThroughLink(change.Paths()...); err != nil {
		return err
	}
	if err := w.refuseWhatWindowsCannotHave(change); err != nil {
		return err
	}
	if err := w.refuseIgnoredCode(change); err != nil {
		return err
	}
	if err := w.refuseOver(waiting, change); err != nil {
		return err
	}
	if err := w.checkPlanned(change, planned, seen); err != nil {
		return err
	}
	return w.apply(change, seen.contents, inIndex, can)
}

// modesOf answers, on Windows, what the index of git has of the files that the change writes with a mode, and of those
// that may be links: git checks a link out there as a file that holds only where it leads. Elsewhere the folder tells.
func (w writer) modesOf(change Change, seen map[string][]byte) (map[string]string, error) {
	if !system.Windows() {
		return nil, nil
	}
	var asked []string
	for _, file := range change.Files {
		source := change.sourceOf(file.Path)
		before, existed := seen[source]
		if file.Executable != nil || existed && !bytes.Contains(before, []byte("\n")) {
			asked = append(asked, file.Path, source)
		}
	}
	return w.modesInIndex(asked)
}

// A person put the link there, and it would become a file with what was written. On Windows git would also commit the
// text of the record as where the link leads, when it checked the link out as a file.
func (w writer) refuseOverLink(change Change, inIndex map[string]string) error {
	for _, file := range change.Files {
		// The link is still where the change moves it from.
		place := change.sourceOf(file.Path)
		info, err := os.Lstat(w.Path(place))
		if inIndex[place] == link || err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link, which xp does not write over, so nothing was changed; "+
				"write the file that it leads to, or take the link out with git, and try again", w.Path(place))
		}
	}
	return nil
}

func (w writer) executables(change Change, inIndex map[string]string) (map[string]bool, error) {
	if system.Windows() {
		can := map[string]bool{}
		for file, mode := range inIndex {
			can[file] = mode == executable
		}
		return can, nil
	}
	var files []string
	for _, file := range change.Files {
		files = append(files, file.Path)
	}
	return w.Executables(files)
}

// Whatever is the reason for a change by hand not to be committed, no write goes over it. What can
// still be committed is, when the write is asked again.
func (w writer) refuseOver(waiting []string, change Change) error {
	left, err := w.status(append([]string{"--ignored", "--"}, change.Paths()...)...)
	if err != nil {
		return err
	}
	var written []string
	for _, file := range change.written() {
		written = append(written, change.sourceOf(file))
	}
	var inSight []string
	for _, entry := range left {
		if !entry.ignored {
			inSight = append(inSight, entry.file)
		}
	}
	ignored, err := w.ignoredCode(w.there(inSight))
	if err != nil {
		return err
	}
	again := false
	for _, entry := range left {
		// Another repository keeps what is in it, and what is ignored and not written goes along in a move.
		if strings.HasSuffix(entry.file, "/") || (entry.ignored || slices.Contains(ignored, entry.file)) && !slices.Contains(written, entry.file) {
			continue
		}
		if records.RecordOf(entry.file) == "" || slices.Contains(waiting, entry.file) {
			return fmt.Errorf("%s has a change by hand that xp cannot commit, so nothing was changed; "+
				"correct the problems that the backlog shows, or commit the change with git, and try again", w.Path(entry.file))
		}
		if entry.ignored {
			w.ignored[entry.file] = true
		}
		again = true
	}
	if again {
		return errChangedMeanwhile
	}
	return nil
}

// Git says nothing of a file in a folder that is another repository, and takes none from there, unless
// it already had something of that folder.
func (w writer) refuseInsideAnother(change Change) error {
	for _, file := range change.written() {
		for _, place := range []string{file, change.sourceOf(file)} {
			for folder := w.Path(path.Dir(place)); folder != filepath.Clean(w.root); folder = filepath.Dir(folder) {
				if _, err := os.Stat(filepath.Join(folder, ".git")); err != nil {
					continue
				}
				held, err := w.run(nil, "ls-files", "-z", "--", folder)
				if err != nil {
					return err
				}
				if held == "" {
					return fmt.Errorf("%s is a git repository of its own, whose files cannot be committed with the records, so nothing was "+
						"changed; move or remove the .git in it, and try again", folder)
				}
			}
		}
	}
	return nil
}

// What is below a link is in a folder of the person, which git does not take.
func (w writer) refuseThroughLink(files ...string) error {
	for _, file := range files {
		for folder := w.Path(path.Dir(file)); folder != filepath.Clean(w.root); folder = filepath.Dir(folder) {
			if info, err := os.Lstat(folder); err == nil && info.Mode()&fs.ModeSymlink != 0 {
				return fmt.Errorf("%s is a link, and xp changes nothing through one, so nothing was changed; remove it, and try again", folder)
			}
		}
	}
	return nil
}

// Records made on one system are checked out on every other. A name that is already there was told by xp check.
func (w writer) refuseWhatWindowsCannotHave(change Change) error {
	for _, file := range change.Files {
		parts := strings.Split(file.Path, "/")
		for n := range parts {
			place := path.Join(parts[:n+1]...)
			// On Windows such a name may answer for a device, which is no file of the records.
			if info, err := os.Lstat(w.Path(place)); err == nil && info.Mode()&(fs.ModeDevice|fs.ModeCharDevice|fs.ModeNamedPipe) == 0 {
				continue
			}
			if reason := records.WindowsRefuses(parts[n]); reason != "" {
				return fmt.Errorf("%s cannot be created, as %s, so nothing was changed; give it another name, and try again", w.Path(place), reason)
			}
		}
	}
	return nil
}

// A commit would join a merge, be lost with a commit that no branch holds, or take the marks of a
// conflict for the text of a record.
func (w writer) refuseUnfinishedWork() error {
	head, err := os.ReadFile(w.git("HEAD"))
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(head), "ref: ") {
		return fmt.Errorf("the repository of the records, %s, is not on a branch, so nothing was changed; finish the rebase, or go back with git switch, and try again", w.root)
	}
	conflicts, err := w.conflicts()
	if err != nil {
		return err
	}
	if len(conflicts) == 0 {
		return w.refuseInCourse()
	}
	text := "there are conflicts in the records, so nothing was changed; correct each file, take it as solved with git add, and try again:"
	if _, err := os.Stat(w.git("MERGE_HEAD")); err == nil && w.remote != "" {
		text = "there is a merge in course in the records, so nothing was changed; correct each file and run xp sync, or leave the merge with git merge --abort in " + w.root + ":"
	}
	for _, file := range conflicts {
		text += "\n" + filepath.Join(w.root, file)
	}
	return errors.New(text)
}

// conflicts answers what git diff --diff-filter=U says, of the whole repository.
func (w writer) conflicts() ([]string, error) {
	w = w.whole()
	if !w.sees() {
		answer, err := w.run(nil, "diff", "--name-only", "--no-relative", "--diff-filter=U", "-z")
		return split(answer), err
	}
	seen, err := w.seenIn()
	var files []string
	for _, entry := range seen {
		if entry.unmerged() {
			files = append(files, entry.file)
		}
	}
	return files, err
}

func (w writer) refuseInCourse() error {
	for file, what := range map[string]string{"MERGE_HEAD": "merge", "CHERRY_PICK_HEAD": "cherry-pick"} {
		if _, err := os.Stat(w.git(file)); err == nil {
			return fmt.Errorf("there is a %s in course in the repository of the records, %s, so nothing was changed; finish or abort it, and try again", what, w.root)
		}
	}
	return nil
}

// A record with a problem waits for its correction, and holds back no other.
// It answers the paths that wait.
func (w writer) commitWhatIsNot(project string) (waiting []string, err error) {
	if err := w.commitTakenOut(project); err != nil {
		return nil, err
	}
	all, err := w.notCommitted(project)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	read, err := records.Read(os.DirFS(w.Path()), project)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	paths := w.withoutBroken(read, slices.Clone(all))
	waiting = slices.DeleteFunc(all, func(file string) bool { return slices.Contains(paths, file) })
	if len(paths) == 0 {
		return waiting, nil
	}
	// Git cannot add a path that is in neither the index nor the folder, as when its deletion is
	// staged. And what was only in the index, with the file as it was committed, is no change any more.
	if err := w.runOn(paths, "reset", "--quiet"); err != nil {
		return nil, err
	}
	// What the person added against a rule of their own was in the index, and is not after the reset.
	added := w
	added.ignored = map[string]bool{}
	for _, file := range paths {
		added.ignored[file] = true
	}
	still, err := added.notCommitted(project)
	if err != nil {
		return nil, err
	}
	paths = slices.DeleteFunc(paths, func(file string) bool { return !slices.Contains(still, file) })
	if len(paths) == 0 {
		return waiting, nil
	}
	seen, err := w.checkByHand(paths, "HEAD")
	if err != nil {
		return nil, err
	}
	taker, done, err := w.taking(seen)
	if err != nil {
		return nil, err
	}
	defer done()
	if err := taker.runOn(paths, "add", "--force", "--all"); err != nil {
		return nil, err
	}
	hadTheme, err := w.themesInHead(read, paths)
	if err != nil {
		return nil, err
	}
	groups := inGroups(read, paths)
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		iteration, _, _ := strings.Cut(key, "/")
		about := strings.TrimSpace(project + " " + iteration)
		message := about + ": " + strings.Join(groups[key].names, ", ") + " changed by hand"
		if err := taker.commitWithModel(modelOf(read, groups[key].paths, hadTheme), groups[key].paths, message+"\n\nBy a person, or by a command of xp that was interrupted."); err != nil {
			return nil, err
		}
	}
	return waiting, nil
}

// The whole record waits: with its file moved and broken, to commit only that the old one is gone
// would take the record out of the repository. The same when its file, or the one of its iteration, got
// almost the right name; with the right one still there, the other is only a copy.
func (w writer) withoutBroken(read records.Project, paths []string) []string {
	there := map[string]bool{}
	for _, iteration := range read.Iterations {
		_, err := os.Stat(w.Path(iteration.Path))
		there[iteration.Path] = err == nil
	}
	for _, item := range read.Items() {
		there[records.RecordOf(item.Path)] = true
	}
	broken := map[string]bool{}
	renamed := map[string]bool{}
	for _, problem := range read.Problems {
		if problem.Record == "" {
			broken[records.RecordOf(problem.Path)] = true
		} else if !there[problem.Record] {
			renamed[problem.Record] = true
		}
	}
	return slices.DeleteFunc(paths, func(file string) bool {
		iteration, _ := records.Place(file)
		record := records.RecordOf(file)
		return broken[record] || renamed[record] || renamed[path.Join(read.Label, iteration, "iteration.md")]
	})
}

type group struct{ names, paths []string }

// The stories of an iteration go together with its file, each spike goes apart with its code, and so
// does the file of the project. What was moved belongs to the iteration, or to the backlog, where it is now.
func inGroups(read records.Project, paths []string) map[string]group {
	now := map[string]string{}
	for _, item := range read.Items() {
		now[records.RecordOf(item.Path)] = item.Path
	}
	groups := map[string]group{}
	for _, file := range paths {
		record := records.RecordOf(file)
		iteration, name := records.Place(cmp.Or(now[record], file))
		key := iteration
		if name == "" {
			name = path.Base(file)
		} else if record == name {
			key += "/" + name
		}
		g := groups[key]
		g.paths = append(g.paths, file)
		if !slices.Contains(g.names, name) {
			g.names = append(g.names, name)
		}
		groups[key] = g
	}
	return groups
}

func (w writer) notCommitted(place string) ([]string, error) {
	// What was seen leaves out a record that is in a folder that git ignores whole.
	var entries []uncommitted
	var err error
	if len(w.ignored) > 0 {
		entries, err = w.status("--ignored", "--", place)
	} else {
		entries, err = w.seenIn(place)
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if records.RecordOf(entry.file) != "" && (!entry.ignored || w.ignored[entry.file]) && !slices.Contains(paths, entry.file) {
			paths = append(paths, entry.file)
		}
	}
	ignored, err := w.ignoredCode(w.there(paths))
	return slices.DeleteFunc(paths, func(file string) bool { return slices.Contains(ignored, file) && !w.ignored[file] }), err
}

type uncommitted struct {
	file    string
	ignored bool
	// What git status says of the index and of the folder, against HEAD and against the index.
	code string
}

func (u uncommitted) unmerged() bool {
	return slices.Contains([]string{"DD", "AU", "UD", "UA", "DU", "AA", "UU"}, u.code)
}

func (w writer) status(args ...string) ([]uncommitted, error) {
	answer, err := w.run(nil, append([]string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames"}, args...)...)
	if err != nil {
		return nil, err
	}
	return uncommittedIn(answer, w.folder), nil
}

func uncommittedIn(answer, folder string) []uncommitted {
	var entries []uncommitted
	for entry := range strings.SplitSeq(strings.TrimSuffix(answer, "\x00"), "\x00") {
		if len(entry) > 3 {
			entries = append(entries, uncommitted{file: strings.TrimPrefix(entry[3:], folder+"/"), ignored: entry[:2] == "!!", code: entry[:2]})
		}
	}
	return entries
}

// Two commits of the same content in the same second would be the same commit, and a host could take
// the one of another for its own.
func (w writer) commit(paths []string, message string) error {
	refused := w.runOn(paths, "commit", "--quiet", "--only", "--cleanup=verbatim", "--message", message+"\n\nXp-Write: "+rand.Text())
	if refused == nil {
		return nil
	}
	left, err := w.leftOf(paths)
	// A person may have committed the change first, with everything else that was there.
	if err == nil && len(left) == 0 {
		return nil
	}
	return unlessNothingIsThere(refused, left)
}

func (w writer) leftOf(paths []string) (left []string, err error) {
	entries, err := w.status()
	for _, entry := range entries {
		if slices.Contains(paths, entry.file) {
			left = append(left, w.Path(entry.file))
		}
	}
	return left, err
}

// nothingToCommit has the write look again, since a person may have saved a file back as it was. It is what is said when
// that does not end, as with what is not committed in the folder of another repository.
type nothingToCommit struct{ left []string }

func (n nothingToCommit) Error() string {
	return "git found nothing to commit, so nothing was changed, and it goes on showing as changed: " + strings.Join(n.left, ", ") +
		"; when it is the folder of another repository, commit or undo there what changed in it, and try again"
}

func (nothingToCommit) Is(target error) bool { return target == errChangedMeanwhile }

// Only when it found nothing to commit git complains on its output, with a list that is of the folder where it looked.
func unlessNothingIsThere(err error, left []string) error {
	failure, failed := errors.AsType[gitFailure](err)
	if !failed || failure.output == "" || failure.message != strings.TrimSpace(failure.output) {
		return err
	}
	if len(left) == 0 {
		return errChangedMeanwhile
	}
	return nothingToCommit{left}
}

// modesGitWouldNotTake are those of the modes that differ from what git commit takes: the mode in the index for a file
// that it has, and a file that cannot be executed for a new one.
func modesGitWouldNotTake(modes, inIndex map[string]string) map[string]string {
	differ := map[string]string{}
	for file, mode := range modes {
		if mode != cmp.Or(inIndex[file], "100644") {
			differ[file] = mode
		}
	}
	return differ
}

// commitWith commits as commit does, with the modes given in place of those that git takes. git commit --only takes the
// mode of each file from the commit before, where the folder does not tell it, so the commit is made from an index
// apart, and the index of the person then takes what was committed.
func (w writer) commitWith(paths []string, modes map[string]string, message string) (err error) {
	if len(modes) == 0 {
		return w.commit(paths, message)
	}
	index := w.git("xp-index")
	apart := []string{"GIT_INDEX_FILE=" + index}
	landed := false
	// Once the commit landed the write stands, as when a person committed it first: undoing the folder would leave
	// HEAD with what is no longer there. The index of the person goes back to HEAD at the next write.
	defer func() {
		if cleaned := os.RemoveAll(index); !landed {
			err = errors.Join(err, cleaned)
		}
	}()
	if err := os.RemoveAll(index); err != nil {
		return err
	}
	if _, err := w.runWith(apart, nil, "read-tree", "HEAD"); err != nil {
		return err
	}
	if _, err := w.runWith(apart, []byte(strings.Join(paths, "\x00")), "add", "--force", "--all", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
		return err
	}
	staged, err := w.entriesOfIndex(apart)
	if err != nil {
		return err
	}
	var lines strings.Builder
	for _, file := range slices.Sorted(maps.Keys(modes)) {
		if entry, isThere := staged[file]; isThere {
			fmt.Fprintf(&lines, "%s %s\t%s\x00", modes[file], entry.object, w.fromRoot(file))
		}
	}
	if _, err := w.runWith(apart, []byte(lines.String()), "update-index", "-z", "--index-info"); err != nil {
		return err
	}
	if _, err := w.runWith(apart, nil, "commit", "--quiet", "--cleanup=verbatim", "--message", message+"\n\nXp-Write: "+rand.Text()); err != nil {
		left, failed := w.leftOf(paths)
		return errors.Join(unlessNothingIsThere(err, left), failed)
	}
	landed = true
	_ = w.runOn(paths, "reset", "--quiet")
	return nil
}

// apply has git commit the mode of each file that it writes as the change asks, also on Windows, where git takes none from
// the folder: inIndex is what the index has there, and can what can be executed now.
func (w writer) apply(change Change, seen map[string][]byte, inIndex map[string]string, can map[string]bool) (err error) {
	var undo []func() error
	var paths, added []string
	var hidden []records.Move
	modes := map[string]string{}
	moving := map[string]content{}
	defer func() {
		if err == nil {
			return
		}
		for _, step := range slices.Backward(undo) {
			if failed := step(); failed != nil {
				err = errors.Join(err, halfUndone{failed})
			}
		}
		// With no path, git would take everything out of the index.
		if len(paths) > 0 {
			_ = w.runOn(paths, "reset", "--quiet")
		}
	}()
	for _, move := range change.Moves {
		along, err := w.goAlong(move)
		if err != nil {
			return err
		}
		hidden = append(hidden, along...)
		moved, undoMove, err := w.move(move, seen, modes, moving)
		if err != nil {
			return err
		}
		undo, paths = append(undo, undoMove), append(paths, moved...)
		for _, file := range moved {
			if inPath(file, move.To) {
				added = append(added, file)
			}
		}
	}
	for _, file := range change.Removed {
		undoRemoval, err := w.remove(file, seen[file])
		if err != nil {
			return err
		}
		undo = append(undo, undoRemoval)
		added = slices.DeleteFunc(added, func(moved string) bool { return moved == file })
		// Git never had a file that was moved and is not there any more.
		if paths = slices.DeleteFunc(paths, func(moved string) bool { return moved == file }); change.sourceOf(file) == file {
			paths = append(paths, file)
		}
	}
	for _, file := range change.Files {
		before, existed := seen[file.Path]
		wasExecutable := can[file.Path]
		if file.Executable != nil && system.Windows() {
			modes[file.Path] = "100644"
			if *file.Executable {
				modes[file.Path] = executable
			}
		}
		created, err := w.replace(file, before, existed)
		undo = append(undo, func() error { return removeFolders(created) })
		if err != nil {
			return err
		}
		undo = append(undo, func() error { return w.restore(file, before, existed, wasExecutable) })
		added = append(added, file.Path)
		if !slices.Contains(paths, file.Path) {
			paths = append(paths, file.Path)
		}
	}
	if err := w.refuseNoLongerIgnored(hidden, nil, "try again"); err != nil {
		return err
	}
	raised, model, undoRaise, err := w.raiseModel(change.Model)
	if err != nil {
		return err
	}
	if raised != "" {
		undo, paths, added = append(undo, undoRaise), append(paths, raised), append(added, raised)
	}
	texts, err := w.textsOfChange(change, moving, model, paths)
	if err != nil {
		return err
	}
	taker, done, err := w.taking(texts)
	if err != nil {
		return err
	}
	defer done()
	// A record that the person ignores is in no commit yet, whether it is new or not.
	if err := taker.runOn(added, "add", "--force"); err != nil {
		return err
	}
	// Git takes a file out by itself when what is in a folder of the same name goes in, and refuses the name of one
	// that is a folder now.
	return taker.commitWith(slices.DeleteFunc(slices.Clone(paths), func(file string) bool {
		return slices.ContainsFunc(added, func(other string) bool { return other != file && inPath(other, file) })
	}), modesGitWouldNotTake(modes, inIndex), change.Message)
}

// textsOfChange answers, by the name from the root, what the commit of the change is to have in its paths.
func (w writer) textsOfChange(change Change, moving map[string]content, model content, paths []string) (map[string]content, error) {
	if !w.checks {
		return nil, nil
	}
	files := map[string]content{}
	for _, file := range paths {
		files[w.fromRoot(file)] = content{}
	}
	for file, text := range moving {
		if slices.Contains(paths, file) {
			files[w.fromRoot(file)] = text
		}
	}
	for _, file := range change.Files {
		there, err := w.look(file.Path)
		if err != nil {
			return nil, err
		}
		mode := "100644"
		if there.mode == executable {
			mode = executable
		}
		files[w.fromRoot(file.Path)] = content{mode: mode, text: file.Content}
	}
	if model.isFile() {
		files[records.ModelFile] = model
	}
	return files, nil
}

// It answers where each committed file was and where it is now; what the person ignores goes along
// and is still ignored.
// On Windows modes gets the mode that the index has of each file that was moved, by where it is now: git takes no
// executable file and no link from the folder there. Moving gets what is in each, also by where it is now.
func (w writer) move(asked records.Move, seen map[string][]byte, modes map[string]string, moving map[string]content) (paths []string, undo func() error, err error) {
	from, to := w.Path(asked.From), w.Path(asked.To)
	tracked, err := w.run(nil, "ls-files", "--stage", "-z", "--", asked.From)
	if err != nil {
		return nil, nil, err
	}
	texts, err := w.textsAsCommitted(split(tracked))
	if err != nil {
		return nil, nil, err
	}
	created, err := w.makeFolders(filepath.Dir(to))
	if err == nil {
		err = renameToNothing(from, to)
	}
	if err != nil {
		return nil, nil, errors.Join(err, removeFolders(created))
	}
	for file, content := range maps.Clone(seen) {
		if inPath(file, asked.From) {
			seen[asked.To+strings.TrimPrefix(file, asked.From)] = content
		}
	}
	for _, entry := range strings.FieldsFunc(tracked, func(r rune) bool { return r == 0 }) {
		about, file, _ := strings.Cut(entry, "\t")
		now := asked.To + strings.TrimPrefix(file, asked.From)
		if slices.Contains(paths, file) {
			continue
		}
		paths = append(paths, file, now)
		moving[now] = texts[file]
		if mode, _, _ := strings.Cut(about, " "); system.Windows() {
			modes[now] = mode
		}
	}
	return paths, func() error { return errors.Join(unlessChanged(renameToNothing(to, from)), removeFolders(created)) }, nil
}

func (w writer) remove(file string, before []byte) (undo func() error, err error) {
	was, err := w.look(file)
	if err != nil {
		return nil, err
	}
	if was.mode == "" || !bytes.Equal(was.text, before) {
		return nil, errChangedMeanwhile
	}
	return func() error { return unlessChanged(w.put(file, content{}, was)) }, w.put(file, was, content{})
}

// A rename would take the place of a file that a person put there meanwhile.
func renameToNothing(from, to string) error {
	return inuse.Move(from, to, func() error {
		if _, err := os.Lstat(to); err == nil {
			return errChangedMeanwhile
		}
		return nil
	})
}

// The last look at the file is right before the rename, so that what a person saved since it was
// read is not lost. It answers the folders that it created, also when it fails.
func (w writer) replace(file records.File, before []byte, existed bool) (created []string, err error) {
	target := w.Path(file.Path)
	if _, err := os.Stat(filepath.Dir(target)); !existed && errors.Is(err, fs.ErrNotExist) {
		return w.createWithFolder(file)
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	mode = modeFor(file, mode)
	written := w.provisional()
	if err := errors.Join(os.WriteFile(written, file.Content, 0o600), os.Chmod(written, mode)); err != nil {
		return nil, inuse.Refused(written, err)
	}
	if err := inuse.Replace(written, target, stillHas(target, before, existed)); err != nil {
		return nil, errors.Join(err, os.Remove(written))
	}
	return nil, nil
}

// provisional answers where to write what then takes its place. On Windows another program may still hold what an
// attempt before left there, and the undo of that attempt has to write too, so what cannot be removed is passed over
// and goes away with a later write.
func (w writer) provisional() string {
	free := "xp-new"
	entries, _ := os.ReadDir(w.git())
	for _, entry := range entries {
		// They come in order of name, so nothing that stays has the name that follows the last one that stays.
		if strings.HasPrefix(entry.Name(), "xp-new") && os.RemoveAll(w.git(entry.Name())) != nil {
			free = entry.Name() + "-"
		}
	}
	return w.git(free)
}

// lookAgain is a variable so that a test can deny it for a moment, as an antivirus on Windows does.
var lookAgain = os.ReadFile

func stillHas(target string, before []byte, existed bool) inuse.Look {
	return func() error {
		now, err := lookAgain(target)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if existed != (err == nil) || !bytes.Equal(now, before) {
			return errChangedMeanwhile
		}
		return nil
	}
}

// Executables answers which of the files can be executed. Windows keeps that only in the index of git, which is asked
// once for all of them.
func (s Store) Executables(files []string) (map[string]bool, error) {
	if system.Windows() {
		return writer{Store: s}.executablesInIndex(files)
	}
	can := map[string]bool{}
	for _, file := range files {
		info, err := os.Stat(s.Path(file))
		can[file] = err == nil && info.Mode().IsRegular() && info.Mode()&0o100 != 0
	}
	return can, nil
}

func (w writer) executablesInIndex(files []string) (map[string]bool, error) {
	modes, err := w.modesInIndex(files)
	can := map[string]bool{}
	for _, file := range files {
		can[file] = modes[file] == executable
	}
	return can, err
}

// modesInIndex answers the mode that the index of git has for each of the files that it has.
func (w writer) modesInIndex(files []string) (map[string]string, error) {
	modes := map[string]string{}
	if len(files) == 0 {
		return modes, nil
	}
	entries, err := w.entriesOfIndex(nil)
	for _, file := range files {
		if entry, isThere := entries[file]; isThere {
			modes[file] = entry.mode
		}
	}
	return modes, err
}

type indexEntry struct{ mode, object string }

// entriesOfIndex answers what the index has in the folder of the writer, by path from there. git ls-files takes no
// paths from its input, and a command line on Windows holds few of them.
func (w writer) entriesOfIndex(variables []string) (map[string]indexEntry, error) {
	answer, err := w.runWith(variables, nil, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	entries := map[string]indexEntry{}
	for entry := range strings.SplitSeq(answer, "\x00") {
		if about, file, isEntry := strings.Cut(entry, "\t"); isEntry {
			if fields := strings.Fields(about); len(fields) == 3 {
				entries[file] = indexEntry{mode: fields[0], object: fields[1]}
			}
		}
	}
	return entries, nil
}

func modeFor(file records.File, now fs.FileMode) fs.FileMode {
	switch {
	case file.Executable == nil:
		return now
	case *file.Executable:
		return now | 0o100
	}
	return now &^ 0o111
}

// A folder without its file is a broken record, so a command that is killed must not leave one.
func (w writer) createWithFolder(file records.File) (created []string, err error) {
	written := w.provisional()
	if err := os.Mkdir(written, 0o700); err != nil {
		return nil, inuse.Refused(written, err)
	}
	inside := filepath.Join(written, path.Base(file.Path))
	if err := errors.Join(os.WriteFile(inside, file.Content, 0o600), os.Chmod(inside, modeFor(file, 0o600))); err != nil {
		return nil, err
	}
	folder := w.Path(path.Dir(file.Path))
	if created, err = w.makeFolders(filepath.Dir(folder)); err == nil {
		err = renameToNothing(written, folder)
	}
	if err != nil {
		return created, errors.Join(err, os.RemoveAll(written))
	}
	return append(created, folder), nil
}

// makeFolders answers only the folders that it created itself, and not one that was there or that a person created
// meanwhile, since the undo takes them away.
func (w writer) makeFolders(folder string) (created []string, err error) {
	var missing []string
	for at := folder; at != filepath.Clean(w.root); at = filepath.Dir(at) {
		if _, err := os.Stat(at); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		missing = append(missing, at)
	}
	for _, at := range slices.Backward(missing) {
		if os.Mkdir(at, 0o700) == nil {
			created = append(created, at)
		}
	}
	return created, inuse.Refused(folder, os.MkdirAll(folder, 0o700))
}

// What a person saved since it was written stays, also when that leaves the write half undone.
func (w writer) restore(written records.File, before []byte, existed, wasExecutable bool) error {
	if existed {
		_, err := w.replace(records.File{Path: written.Path, Content: before, Executable: &wasExecutable}, written.Content, true)
		return unlessChanged(err)
	}
	target := w.Path(written.Path)
	if info, err := os.Lstat(target); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return unlessChanged(inuse.Remove(target, stillHas(target, written.Content, true)))
}

// removeFolders takes away what makeFolders created, where a person may have put something since: in a folder, which
// then stays, or in its place.
func removeFolders(created []string) error {
	for _, folder := range slices.Backward(created) {
		err := inuse.Remove(folder, stillEmptyFolder(folder))
		if unlessChanged(err) != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return nil
}

// halfUndone ends the command: another attempt would take what stays of this one for what a person did.
type halfUndone struct{ error }

func stillEmptyFolder(folder string) inuse.Look {
	return func() error {
		if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
			return errChangedMeanwhile
		}
		inside, err := os.ReadDir(folder)
		if len(inside) > 0 {
			return errChangedMeanwhile
		}
		return err
	}
}

func unlessChanged(err error) error {
	if errors.Is(err, errChangedMeanwhile) {
		return nil
	}
	return err
}

// remembered answers each file always as it was first read: what a write decides and what it builds
// come from the same content, the one that replace looks for before it writes.
type remembered struct {
	fs.FS
	contents map[string][]byte
	// What else was asked, and what was first answered: the names in a folder, whether a file is there.
	others map[string]string
}

func (r remembered) ReadFile(name string) ([]byte, error) {
	if content, read := r.contents[name]; read {
		return bytes.Clone(content), nil
	}
	content, err := fs.ReadFile(r.FS, name)
	if err == nil {
		r.contents[name] = bytes.Clone(content)
	} else {
		r.remember("read "+name, "", err)
	}
	return content, err
}

func (r remembered) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(r.FS, name)
	r.remember("list "+name, inOneText(entries), err)
	return entries, err
}

func (r remembered) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(r.FS, name)
	kind := ""
	if err == nil {
		kind = info.Mode().Type().String()
	}
	r.remember("find "+name, kind, err)
	return info, err
}

func (r remembered) remember(asked, answer string, err error) {
	if _, isKnown := r.others[asked]; !isKnown {
		r.others[asked] = fmt.Sprint(answer, err)
	}
}

func inOneText(entries []fs.DirEntry) string {
	var text strings.Builder
	for _, entry := range entries {
		text.WriteString(entry.Name() + "/" + entry.Type().String() + "/")
	}
	return text.String()
}

// isStillThere answers whether who reads all of it again now is answered the same.
func (r remembered) isStillThere() bool {
	now := remembered{FS: r.FS, contents: map[string][]byte{}, others: map[string]string{}}
	for name := range r.contents {
		_, _ = now.ReadFile(name)
	}
	for asked := range r.others {
		switch what, name, _ := strings.Cut(asked, " "); what {
		case "read":
			_, _ = now.ReadFile(name)
		case "list":
			_, _ = now.ReadDir(name)
		case "find":
			_, _ = now.Stat(name)
		}
	}
	return maps.EqualFunc(r.contents, now.contents, bytes.Equal) && maps.Equal(r.others, now.others)
}
