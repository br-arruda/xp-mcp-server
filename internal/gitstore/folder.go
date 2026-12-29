package gitstore

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const (
	joinFile = "xp-joining"
	// It has the commit of each side while a merge is open, and until what git does not have of the spikes is in its place.
	mergeFile = "xp-merging"
	mergeHead = "MERGE_HEAD"
)

// advance takes the folder, the index and the branch from one commit to another. It is kept in a file
// while it is done, so that the next command finishes what a killed one started.
type advance struct {
	From, Head, Tree string
	// The records that took another number go first, as folders, with what git does not hold of them; and
	// Moved is the commit or the tree that has only that done, from which each file goes to what it is in Tree.
	Moves []records.Move
	Moved string
	// The folders of the spikes that the other host moved, from where the moves leave them, for what git does not have.
	// In a merge to solve, they go only when it is concluded.
	Along []records.Move
	// The versions in conflict, when what is left is a merge to solve.
	Stages string
	toSolve
	Notices Notices
}

// toSolve is a merge that a person has to solve.
type toSolve struct {
	// The commit of the other side.
	Merging   string
	Conflicts []string
	// The places of the items that each side moved to another place.
	InTwo []string `json:",omitempty"`
}

// content is what is at a path: nothing, when it has no mode.
type content struct {
	mode string
	text []byte
}

// On Windows the folder keeps no executable bit, and git there may check a link out as a file that holds where it leads,
// so the mode of a file says nothing of what git has.
func (c content) is(other content) bool {
	sameMode := c.mode == other.mode || system.Windows() && c.isFile() && other.isFile()
	return sameMode && bytes.Equal(c.text, other.text)
}

func (c content) isFile() bool { return c.mode != "" && c.mode != folder }

const (
	executable = "100755"
	link       = "120000"
	submodule  = "160000"
	folder     = "040000"
)

type step struct {
	file     string
	old, new content
}

func (w writer) steps(a advance) ([]step, error) {
	from, err := w.treeOf(a.Moved)
	if err != nil {
		return nil, err
	}
	answer, err := w.run(nil, "diff-tree", "-r", "-z", "--no-renames", from, a.Tree)
	if err != nil {
		return nil, err
	}
	var steps []step
	var objects []string
	parts := strings.Split(answer, "\x00")
	for n := 0; n+1 < len(parts); n += 2 {
		fields := strings.Fields(strings.TrimPrefix(parts[n], ":"))
		if fields[0] == submodule || fields[1] == submodule {
			continue
		}
		steps = append(steps, step{file: parts[n+1], old: content{mode: modeIn(fields[0])}, new: content{mode: modeIn(fields[1])}})
		objects = append(objects, fields[2], fields[3])
	}
	texts, err := w.contents(objects)
	if err != nil {
		return nil, err
	}
	for n := range steps {
		steps[n].old.text, steps[n].new.text = texts[2*n], texts[2*n+1]
	}
	// A file may take the place of a folder, or the other way round.
	slices.SortStableFunc(steps, func(a, b step) int { return cmp.Compare(min(len(a.new.mode), 1), min(len(b.new.mode), 1)) })
	return steps, nil
}

func modeIn(mode string) string {
	if strings.Trim(mode, "0") == "" {
		return ""
	}
	return mode
}

func (w writer) contents(objects []string) ([][]byte, error) {
	var wanted []string
	for _, object := range objects {
		if strings.Trim(object, "0") != "" {
			wanted = append(wanted, object)
		}
	}
	answer, err := w.run([]byte(strings.Join(wanted, "\n")+"\n"), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return textsIn(answer, objects)
}

func textsIn(answer string, objects []string) ([][]byte, error) {
	texts := make([][]byte, len(objects))
	for n, object := range objects {
		if strings.Trim(object, "0") == "" {
			continue
		}
		head, rest, _ := strings.Cut(answer, "\n")
		fields := strings.Fields(head)
		size, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil || len(rest) <= size {
			return nil, fmt.Errorf("git has not the whole content of %s: %s", object, head)
		}
		texts[n], answer = []byte(rest[:size]), rest[size+1:]
	}
	return texts, nil
}

func (w writer) look(file string) (content, error) {
	info, err := os.Lstat(w.Path(file))
	// A path below what is a file has nothing.
	if errors.Is(err, fs.ErrNotExist) || err != nil && strings.Contains(err.Error(), "not a directory") {
		return content{}, nil
	}
	if err != nil {
		return content{}, err
	}
	switch {
	case info.IsDir():
		return content{mode: folder}, nil
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(w.Path(file))
		// Windows keeps where a link leads with \, and git with /.
		if system.Windows() {
			target = strings.ReplaceAll(target, `\`, "/")
		}
		return content{mode: link, text: []byte(target)}, err
	}
	mode := "100644"
	if info.Mode().Perm()&0o100 != 0 {
		mode = executable
	}
	text, err := os.ReadFile(w.Path(file))
	return content{mode: mode, text: text}, err
}

// put changes a file only while it is as it was seen, as any write of xp does.
func (w writer) put(file string, seen, wanted content) error {
	w.lookAgain()
	if err := w.refuseThroughLink(file); err != nil {
		return err
	}
	target, written := w.Path(file), w.provisional()
	if wanted.mode != "" {
		parent := filepath.Dir(target)
		if err := errors.Join(inuse.Refused(parent, os.MkdirAll(parent, 0o700)), inuse.Refused(written, errors.Join(os.RemoveAll(written), w.create(written, target, wanted)))); err != nil {
			return err
		}
	}
	look := func() error {
		now, err := w.look(file)
		if err == nil && !now.is(seen) {
			return errChangedMeanwhile
		}
		return err
	}
	if wanted.mode != "" {
		if err := inuse.Replace(written, target, look); err != nil {
			return errors.Join(err, os.RemoveAll(written))
		}
		return nil
	}
	if err := inuse.Remove(target, look); err != nil {
		return err
	}
	for parent := filepath.Dir(target); parent != filepath.Clean(w.root) && os.Remove(parent) == nil; {
		parent = filepath.Dir(parent)
	}
	return nil
}

// makeLink is a variable so that a test can see what a person on Windows gets, who has no right to make one.
var makeLink = os.Symlink

func (w writer) create(written, target string, wanted content) error {
	if wanted.mode == link {
		err := makeLink(string(wanted.text), written)
		if err == nil || !system.Windows() {
			return err
		}
		// Git checks a link out there as such a file, where Windows does not let it make one.
		return os.WriteFile(written, wanted.text, 0o600)
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm() &^ 0o111
	}
	if wanted.mode == executable {
		mode |= 0o100
	}
	return errors.Join(os.WriteFile(written, wanted.text, 0o600), os.Chmod(written, mode))
}

func (w writer) advance(a advance) (err error) {
	steps, err := w.steps(a)
	if err != nil {
		return err
	}
	seen, err := w.refuseOverHand(a, steps)
	if err != nil {
		return err
	}
	before, err := w.entriesOf(a.Moved)
	if err != nil {
		return err
	}
	after, err := w.entriesOf(a.Tree)
	if err != nil {
		return err
	}
	along, err := w.goAlongInJoin(a, before, after, nil)
	if err != nil {
		return err
	}
	if a.Merging == "" {
		a.Along = along
	}
	if err := w.keep(a); err != nil {
		return err
	}
	hasLanded := false
	var undo []func() error
	defer func() {
		if err == nil {
			return
		}
		// To git, a folder without what the branch has is of a person who takes back what another host wrote.
		if hasLanded {
			err = stoppedMidway(err, "the join of what another host wrote stopped midway, and what it changed stays")
			return
		}
		for _, back := range slices.Backward(undo) {
			err = errors.Join(err, unlessChanged(back()))
		}
		err = errors.Join(err, os.RemoveAll(w.git(joinFile)))
	}()
	for _, move := range a.Moves {
		if err := renameToNothing(w.Path(move.From), w.Path(move.To)); err != nil {
			return err
		}
		undo = append(undo, func() error { return renameToNothing(w.Path(move.To), w.Path(move.From)) })
	}
	for _, step := range steps {
		was := seen[step.file]
		if was.is(step.new) {
			continue
		}
		if err := w.put(step.file, was, step.new); err != nil {
			return err
		}
		undo = append(undo, func() error { return w.put(step.file, step.new, was) })
	}
	takeBack, err := w.takeAll(a.Along)
	undo = append(undo, takeBack)
	if err != nil {
		return err
	}
	undo = append(undo, func() error { return w.resetIndex(a) })
	hasLanded, err = w.settle(a)
	return err
}

// beforeTheMoves answers where a file is while no record was moved yet, or nothing when it is nowhere.
func (a advance) beforeTheMoves(file string) string {
	for _, move := range slices.Backward(a.Moves) {
		if inPath(file, move.To) {
			file = move.From + strings.TrimPrefix(file, move.To)
		} else if inPath(file, move.From) {
			return ""
		}
	}
	return file
}

func (w writer) resetIndex(a advance) error {
	from, err := w.treeOf(a.From)
	if err != nil {
		return err
	}
	changed, err := w.run(nil, "diff-tree", "-r", "-z", "--no-renames", "--name-only", from, a.Tree)
	if err != nil || changed == "" {
		return err
	}
	return w.runOn(split(changed), "reset", "--quiet")
}

// What is in the folder and in no commit stays there, so nothing arrives over it.
func (w writer) refuseOverHand(a advance, steps []step) (map[string]content, error) {
	uncommitted, err := w.status("--untracked-files=no")
	if err != nil {
		return nil, err
	}
	dirty := map[string]bool{}
	for _, entry := range uncommitted {
		dirty[entry.file] = true
	}
	seen := map[string]content{}
	var change Change
	for _, step := range steps {
		file := a.beforeTheMoves(step.file)
		if file == "" {
			continue
		}
		now, err := w.look(file)
		if err != nil {
			return nil, err
		}
		if dirty[file] || (now.mode == "") != (step.old.mode == "") && (now.mode != folder || step.old.mode != "" || !w.isEmptied(step.file, steps)) {
			wayOut := "move the file"
			if dirty[file] {
				wayOut = "commit the change or undo it with git"
			}
			return nil, stuck{fmt.Errorf("%s has a change by hand that xp cannot commit, and what another host wrote has the same file, so nothing arrives; "+
				"correct the problems that the backlog shows, or %s, and run xp sync", w.Path(file), wayOut)}
		}
		if now.mode == folder {
			now = content{}
		}
		seen[step.file] = now
		change.Files = append(change.Files, records.File{Path: step.file})
	}
	for _, move := range a.Moves {
		if _, err := os.Lstat(w.Path(move.To)); err == nil {
			return nil, stuck{fmt.Errorf("%s is in the way of a record that needs another number, so nothing arrives; move it, and run xp sync", w.Path(move.To))}
		}
	}
	if err := w.refuseInsideAnother(change); err != nil {
		return nil, stuck{err}
	}
	return seen, nil
}

// isEmptied tells whether all that is in a folder leaves it, so that a file may take its place.
func (w writer) isEmptied(place string, steps []step) bool {
	err := filepath.WalkDir(w.Path(place), func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		leaves := slices.ContainsFunc(steps, func(step step) bool { return step.new.mode == "" && w.Path(step.file) == file })
		if !leaves {
			return errChangedMeanwhile
		}
		return nil
	})
	return err == nil
}

func (w writer) keep(a advance) error {
	kept, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return w.writeWhole(joinFile, kept)
}

// writeWhole leaves no half of a file of xp when the command is killed.
func (w writer) writeWhole(file string, content []byte) error {
	written := w.provisional()
	err := inuse.Refused(written, errors.Join(os.RemoveAll(written), os.WriteFile(written, content, 0o600)))
	if err == nil {
		err = inuse.Replace(written, w.git(file), nil)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(written))
	}
	return nil
}

// settle makes git know what the folder already has. The branch goes last, except for a merge, which
// is in course only when the rest is there. It tells whether git had the join, because git asked later may answer
// otherwise: a person may rewrite the commit meanwhile.
func (w writer) settle(a advance) (hasLanded bool, err error) {
	from, err := w.treeOf(a.From)
	if err != nil {
		return false, err
	}
	conflicts, err := w.run(nil, "ls-files", "--unmerged")
	if err != nil {
		return false, err
	}
	if conflicts == "" {
		if _, err := w.run(nil, "read-tree", "-i", "-m", from, a.Tree); err != nil {
			return false, err
		}
		if a.Stages != "" {
			if _, err := w.run([]byte(a.Stages), "update-index", "-z", "--index-info"); err != nil {
				return false, err
			}
		}
		// It fails with conflicts, and only saves git from reading again what did not change.
		_, _ = w.run(nil, "update-index", "-q", "--unmerged", "--refresh")
	}
	if a.Head != a.From {
		if _, err := w.run(nil, "update-ref", "-m", "xp: join", "HEAD", a.Head, a.From); err != nil {
			// It may fail after it moved the branch.
			state, unknown := w.standingOf(a)
			return unknown != nil || state >= unopened, err
		}
	}
	if a.Merging != "" {
		if err := w.openMerge(a); err != nil {
			return a.Head != a.From, err
		}
	}
	return true, w.forget(a)
}

// openMerge writes MERGE_HEAD last and whole, because it alone says that the merge is open, also when no branch moved.
func (w writer) openMerge(a advance) error {
	message := mergeMessage + "\n\n# Conflicts:\n"
	for _, file := range a.Conflicts {
		message += listedConflict + file + "\n"
	}
	for _, part := range [][2]string{{mergeFile, a.Head + " " + a.Merging}, {"MERGE_MSG", message}, {"MERGE_MODE", ""}, {mergeHead, a.Merging + "\n"}} {
		if err := w.writeWhole(part[0], []byte(part[1])); err != nil {
			return err
		}
	}
	return nil
}

// standing is what became of a join that was started, by what git has now.
type standing int

const (
	// A person went on from before it, by a commit, a merge or a conflict of their own.
	gone standing = iota
	// Git is where the join found it.
	pending
	// Git has the join, except that its merge is still to open.
	unopened
	// Git has the join. The folder had all of it before, so what differs there was changed by a person since.
	landed
)

func (w writer) standingOf(a advance) (standing, error) {
	head, err := w.ask("rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return gone, err
	}
	merging, joined := w.merging(), a.Head
	if a.Head == a.From {
		// Only the merge itself tells that such a join is there.
		if merging == a.Merging {
			return landed, nil
		}
		joined = a.Merging
	}
	isIn, err := w.isInside(joined, head)
	if err != nil {
		// What git dropped, for which alone it ends with 1, is in no branch.
		_, dropped := w.run(nil, "cat-file", "-e", joined)
		if failure, failed := errors.AsType[gitFailure](dropped); !failed || failure.code != 1 {
			return gone, err
		}
	}
	switch {
	case !isIn && (head != a.From || merging != ""):
		return gone, nil
	case isIn && (a.Merging == "" || a.Head == a.From || head != a.Head || merging != ""):
		return landed, nil
	}
	conflicts, isOfJoin, err := w.conflictsNow(a)
	switch {
	case !isIn && conflicts && !isOfJoin:
		return gone, err
	case !isIn:
		return pending, err
	case !isOfJoin:
		return landed, err
	}
	return unopened, err
}

// conflictsNow answers whether there are conflicts, and whether they are the ones that the join left, with all that the
// other host wrote beside them: a merge opened over others, or after a person left it, would conclude without that.
func (w writer) conflictsNow(a advance) (are, isOfJoin bool, err error) {
	conflicts, err := w.run(nil, "ls-files", "--unmerged")
	if err != nil || conflicts == "" {
		return false, false, err
	}
	changed, err := w.run(nil, "diff-index", "--cached", "--name-only", "--no-renames", "-z", a.Tree)
	isOther := func(file string) bool { return !slices.Contains(a.Conflicts, file) }
	return true, !slices.ContainsFunc(split(changed), isOther), err
}

// merging answers the commit that is being merged, by xp or by a person, or nothing.
func (w writer) merging() string {
	commit, _ := os.ReadFile(w.git(mergeHead))
	return strings.TrimSpace(string(commit))
}

// forget takes away what was kept of a join that is done, after what it has to tell is kept apart.
func (w writer) forget(a advance) error {
	a.Notices.Join = a.Head + " " + a.Merging
	if err := w.leaveToTell(a.Notices); err != nil {
		return err
	}
	return inuse.Remove(w.git(joinFile), nil)
}

func stoppedMidway(err error, join string) error {
	if cause, when, stopped := inuse.Stopped(err); stopped {
		return fmt.Errorf("%s, so %s; %s, the next command of xp finishes it", cause, join, when)
	}
	return fmt.Errorf("%w, so %s; once that is solved, the next command of xp finishes it", err, join)
}

const mergeMessage = "Join of what another host wrote, with its conflicts solved"

// finishJoin goes on with what a killed command started. A file that a person changed since is left as
// it is, as one more change by hand.
func (w writer) finishJoin() error {
	w = w.whole()
	kept, err := os.ReadFile(w.git(joinFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var a advance
	if err := json.Unmarshal(kept, &a); err != nil {
		return fmt.Errorf("%s: %w", w.git(joinFile), err)
	}
	const again = "the join of what another host wrote, which a command left unfinished, stopped midway again"
	if a.Merging != "" {
		a.Notices.Merge = &a.toSolve
	}
	state, err := w.standingOf(a)
	if err != nil {
		return err
	}
	if state == unopened {
		if err := w.openMerge(a); err != nil {
			return stoppedMidway(err, again)
		}
	}
	if state >= unopened {
		if err := w.forget(a); err != nil {
			return stoppedMidway(err, again)
		}
		return nil
	}
	steps, err := w.steps(a)
	// What was started is no more: a person went on without it, or git dropped its objects.
	if state == gone || err != nil {
		return os.Remove(w.git(joinFile))
	}
	started := false
	for _, move := range a.Moves {
		_, err := os.Lstat(w.Path(move.To))
		started = started || err == nil
	}
	now := map[string]content{}
	for _, step := range steps {
		if now[step.file], err = w.look(step.file); err != nil {
			return err
		}
		started = started || now[step.file].is(step.new)
	}
	if !started {
		return os.Remove(w.git(joinFile))
	}
	err = w.finish(a, steps)
	// What the join had already changed stays, as it is the rest of it that is still to do.
	if err == nil || errors.Is(err, errChangedMeanwhile) {
		return err
	}
	return stoppedMidway(err, again)
}

func (w writer) finish(a advance, steps []step) error {
	for _, move := range a.Moves {
		_, gone := os.Lstat(w.Path(move.From))
		if _, err := os.Lstat(w.Path(move.To)); err == nil || gone != nil {
			continue
		}
		if err := renameToNothing(w.Path(move.From), w.Path(move.To)); err != nil {
			return err
		}
	}
	for _, step := range steps {
		now, err := w.look(step.file)
		if err != nil {
			return err
		}
		if now.is(step.new) || now.mode != "" && !now.is(step.old) {
			continue
		}
		if err := w.put(step.file, now, step.new); err != nil {
			return err
		}
	}
	if _, err := w.takeAll(a.Along); err != nil {
		return err
	}
	_, err := w.settle(a)
	return err
}
