package gitstore

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// goAlongInJoin answers what is beside the code of a spike and in no commit, and where it goes after the moves of the
// join, when the other host took the spike to another iteration. It refuses the join when git would see there what it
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
			if inPath(moved, move.From) {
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
		return along, err
	}
	found, err := w.rulesOver(hidden, after, left)
	if err != nil {
		return nil, err
	}
	if err := w.refuseNoLongerIgnored(hidden, found, "run xp sync"); err != nil {
		return nil, stuck{err}
	}
	return along, nil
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

// movedIn answers the items that are in one other place after. One that is in two, or in none, has no place to go to.
func (e entries) movedIn(after entries) []records.Move {
	var moves []records.Move
	now := after.places()
	for item, was := range e.places() {
		if is := now[item]; len(was) == 1 && len(is) == 1 && was[0] != is[0] {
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
	for _, move := range along {
		if err := w.refuseThroughLink(move.To); err != nil {
			return stuck{err}
		}
		_, err := os.Lstat(w.Path(move.To))
		isThere := err == nil && a.beforeTheMoves(move.To) != ""
		for file := range after {
			isThere = isThere || inPath(file, move.To) || inPath(move.To, file)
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
	rules, objects := map[string]string{}, map[string]string{}
	for _, file := range files {
		for folder := path.Dir(file.To); ; folder = path.Dir(folder) {
			rule := path.Join(folder, ".gitignore")
			if mode, object, _ := strings.Cut(after[rule], " "); strings.HasPrefix(mode, "100") {
				objects[rule] = object
			} else if here := cmp.Or(left[rule], rule); (left[rule] != "" || after[rule] == asItIsHere) && rules[rule] == "" {
				text, err := os.ReadFile(w.Path(here))
				if err != nil {
					return nil, err
				}
				rules[rule] = string(text)
			}
			if folder == "." {
				break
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

// take moves what is in no commit, and leaves no empty folder behind, which would be a record with no file.
func (w writer) take(move records.Move) error {
	if err := w.refuseThroughLink(move.From, move.To); err != nil {
		return err
	}
	from, to := w.Path(move.From), w.Path(move.To)
	if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), renameToNothing(from, to)); err != nil {
		return err
	}
	for parent := filepath.Dir(from); parent != filepath.Clean(w.root) && os.Remove(parent) == nil; {
		parent = filepath.Dir(parent)
	}
	return nil
}

// takeAll answers how to put back what it took, also when it fails.
func (w writer) takeAll(along []records.Move) (undo func() error, err error) {
	done := 0
	undo = func() (err error) {
		for _, move := range slices.Backward(along[:done]) {
			err = errors.Join(err, unlessChanged(w.take(records.Move{From: move.To, To: move.From})))
		}
		return err
	}
	for _, move := range along {
		if err := w.take(move); err != nil {
			return undo, err
		}
		done++
	}
	return undo, nil
}

// Such an entry is of a file that the person left in the folder, whose content no commit has yet.
const asItIsHere = "as it is here"

// concludeSpikes takes to its place, before the merge is judged, what git does not have of each spike. Until then
// it waits where it was, so that a merge that is left finds it there.
func (w writer) concludeSpikes() (undo func() error, err error) {
	undo = func() error { return nil }
	held, err := w.run(nil, "ls-files", "-z")
	if err != nil {
		return undo, err
	}
	after := entries{}
	for _, file := range w.there(split(held)) {
		after[file] = asItIsHere
	}
	before, err := w.entriesOf("HEAD")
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
	along, err := w.goAlongInJoin(advance{}, before, after, rules)
	if err != nil {
		return undo, err
	}
	return w.takeAll(along)
}
