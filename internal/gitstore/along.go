package gitstore

import (
	"cmp"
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
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// goAlongInJoin answers what is beside the code of a spike and in no commit, and where it goes after the moves of the
// join, as the folder of each spike that the other host took to another iteration, or out, with no place. It refuses the join when git would see there what it
// ignores here, or when something is in the way. The rules are of a .gitignore that is here no more, and hid it.
func (w writer) goAlongInJoin(a advance, before, after entries, rules map[string]string) ([]records.Move, error) {
	answer, err := w.run(nil, "ls-files", "--others", "-z")
	if err != nil {
		return nil, err
	}
	others := split(answer)
	isIgnored, err := w.hiddenAmong(others, rules)
	if err != nil {
		return nil, err
	}
	moves := before.movedIn(after)
	left := map[string]string{}
	var along, hidden []records.Move
	for _, file := range others {
		// Another repository ends in a slash, and goes whole.
		file = strings.TrimSuffix(file, "/")
		moved := a.afterTheMoves(file)
		to := moved
		for _, move := range moves {
			if move.To != "" && inPath(moved, move.From) {
				to = move.To + strings.TrimPrefix(moved, move.From)
			}
		}
		left[to] = file
		if to != moved {
			along = append(along, records.Move{From: moved, To: to})
		}
		if isIgnored[file] {
			hidden = append(hidden, records.Move{From: file, To: to})
		}
	}
	if err := w.refuseInTheWay(a, along, after); err != nil || len(hidden) == 0 {
		return moves, err
	}
	found, err := w.rulesOver(hidden, after, left)
	if err != nil {
		return nil, err
	}
	if err := w.refuseNoLongerIgnored(hidden, found, "run xp sync"); err != nil {
		return nil, stuck{err}
	}
	return moves, nil
}

func (w writer) hiddenAmong(files []string, rules map[string]string) (map[string]bool, error) {
	code := slices.DeleteFunc(slices.Clone(files), func(file string) bool { return !records.IsCode(inProject(file)) })
	ignored, err := w.ignoredCode(code)
	if err == nil && len(rules) > 0 {
		var also []string
		also, err = w.ignoredBy(rules, code)
		ignored = append(ignored, also...)
	}
	found := map[string]bool{}
	for _, file := range ignored {
		found[file] = true
	}
	return found, err
}

// movedIn answers the spikes that are in one other place after, or in none. One that is in two has no place to go to.
func (e entries) movedIn(after entries) []records.Move {
	var moves []records.Move
	now := after.places()
	for item, was := range e.places() {
		is := append(now[item], "")
		if path.Ext(item) != ".md" && len(was) == 1 && len(is) < 3 && was[0] != is[0] {
			moves = append(moves, records.Move{From: was[0], To: is[0]})
		}
	}
	return moves
}

func (a advance) afterTheMoves(file string) string {
	for _, move := range a.Moves {
		if inPath(file, move.From) {
			file = move.To + strings.TrimPrefix(file, move.From)
		}
	}
	return file
}

func (w writer) refuseInTheWay(a advance, along []records.Move, after entries) error {
	folders := map[string]bool{}
	for file := range after {
		for folder := path.Dir(file); !folders[folder]; folder = path.Dir(folder) {
			folders[folder] = true
		}
	}
	for _, move := range along {
		_, err := os.Lstat(w.Path(move.To))
		isThere := err == nil && a.beforeTheMoves(move.To) != "" || folders[move.To]
		for place := move.To; place != "."; place = path.Dir(place) {
			isThere = isThere || after[place] != ""
		}
		if isThere {
			return stuck{fmt.Errorf("another host moved the spike of %s, and %s is in its place there, so nothing arrives; move one of the two, and run xp sync",
				w.Path(move.From), w.Path(move.To))}
		}
	}
	return nil
}

// rulesOver answers each .gitignore that there will be over the files: the one that arrives or stays in git, or the one
// that is only in the folder, by where it goes.
func (w writer) rulesOver(files []records.Move, after entries, left map[string]string) (map[string]string, error) {
	rules, objects, seen := map[string]string{}, map[string]string{}, map[string]bool{}
	for _, file := range files {
		for folder := path.Dir(file.To); !seen[folder]; folder = path.Dir(folder) {
			seen[folder] = true
			rule := path.Join(folder, ".gitignore")
			if mode, object, _ := strings.Cut(after[rule], " "); strings.HasPrefix(mode, "100") {
				objects[rule] = object
			} else if here := cmp.Or(left[rule], rule); left[rule] != "" || after[rule] == asItIsHere {
				text, err := os.ReadFile(w.Path(here))
				if err != nil {
					return nil, err
				}
				rules[rule] = string(text)
			}
		}
	}
	return rules, w.addTexts(rules, objects)
}

func (w writer) addTexts(rules, objects map[string]string) error {
	names := slices.Sorted(maps.Keys(objects))
	var wanted []string
	for _, name := range names {
		wanted = append(wanted, objects[name])
	}
	texts, err := w.contents(wanted)
	for n, text := range texts {
		rules[names[n]] = string(text)
	}
	return err
}

// take moves what is left of the folder of a spike, which is in no commit, over nothing that is there. A folder
// with no file at all would be a broken record, so it is not left behind. It notes what it moved.
func (w writer) take(move records.Move, done *[]records.Move) error {
	if _, err := os.Lstat(w.Path(move.From)); err != nil {
		return nil
	}
	if move.To != "" {
		if err := errors.Join(w.refuseThroughLink(move.From, move.To), w.takeInto(move, done)); err != nil {
			return err
		}
	}
	var folders []string
	err := filepath.WalkDir(w.Path(move.From), func(file string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			folders = nil
			return cmp.Or(err, fs.SkipAll)
		}
		folders = append(folders, file)
		return nil
	})
	for _, folder := range slices.Backward(folders) {
		_ = os.Remove(folder)
	}
	for parent := w.Path(path.Dir(move.From)); parent != filepath.Clean(w.root) && os.Remove(parent) == nil; {
		parent = filepath.Dir(parent)
	}
	return err
}

func (w writer) takeInto(move records.Move, done *[]records.Move) error {
	from, to := w.Path(move.From), w.Path(move.To)
	there, err := os.Lstat(to)
	if errors.Is(err, fs.ErrNotExist) {
		if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), inuse.Move(from, to, nil)); err != nil {
			return err
		}
		*done = append(*done, move)
		return nil
	}
	if here, hereErr := os.Lstat(from); errors.Join(err, hereErr) != nil || !here.IsDir() || !there.IsDir() {
		return errors.Join(err, hereErr)
	}
	// Git would take the files of a repository for the ones of the spike if a part of it was not there.
	for _, folder := range []string{from, to} {
		if _, err := os.Lstat(filepath.Join(folder, ".git")); err == nil {
			return nil
		}
	}
	inside, err := os.ReadDir(from)
	for _, entry := range inside {
		name := "/" + entry.Name()
		err = errors.Join(err, w.takeInto(records.Move{From: move.From + name, To: move.To + name}, done))
	}
	return err
}

// takeAll answers how to put back what it took, also when it fails.
func (w writer) takeAll(moves []records.Move) (undo func() error, err error) {
	var done []records.Move
	undo = func() (err error) {
		for _, move := range slices.Backward(done) {
			from := w.Path(move.From)
			err = errors.Join(err, os.MkdirAll(filepath.Dir(from), 0o700), unlessChanged(renameToNothing(w.Path(move.To), from)))
		}
		return err
	}
	for _, move := range moves {
		if err := w.take(move, &done); err != nil {
			return undo, err
		}
	}
	return undo, nil
}

// Such an entry is of a file that the person left in the folder, whose content no commit has yet.
const asItIsHere = "as it is here"

// concludeSpikes takes to its place, before the merge is judged, what git does not have of each spike. Until then
// it waits where it was, so that a merge that is left finds it there. The commit is the last one before the merge.
func (w writer) concludeSpikes(commit string) (undo func() error, err error) {
	undo = func() error { return nil }
	held, err := w.run(nil, "ls-files", "-z")
	if err != nil {
		return undo, err
	}
	after := entries{}
	for _, file := range w.there(split(held)) {
		after[file] = asItIsHere
	}
	before, err := w.entriesOf(commit)
	if err != nil {
		return undo, err
	}
	rules, objects := map[string]string{}, map[string]string{}
	for file, entry := range before {
		if path.Base(file) == ".gitignore" {
			_, objects[file], _ = strings.Cut(entry, " ")
		}
	}
	if err := w.addTexts(rules, objects); err != nil {
		return undo, err
	}
	moves, err := w.goAlongInJoin(advance{}, before, after, rules)
	if err != nil {
		return undo, err
	}
	return w.takeAll(moves)
}

// finishMerge does what is left of a merge that the person concluded with git, and not with xp sync.
func (w writer) finishMerge() error {
	kept, err := os.ReadFile(w.git(mergeFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, open := os.Stat(w.git("MERGE_HEAD")); err != nil || open == nil {
		return err
	}
	before, merged, _ := strings.Cut(string(kept), " ")
	isDone, err := w.isInside(merged, "HEAD")
	if err != nil {
		return err
	}
	if isDone {
		if undo, err := w.concludeSpikes(before); err != nil {
			return errors.Join(err, undo())
		}
	}
	return os.Remove(w.git(mergeFile))
}
