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

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// refuseIgnoredNoMore refuses the join when git would see after it what it ignores here beside the code of a spike.
func (w writer) refuseIgnoredNoMore(a advance, after entries) error {
	answer, err := w.run(nil, "ls-files", "--others", "-z")
	if err != nil {
		return err
	}
	others := split(answer)
	isIgnored, err := w.hiddenAmong(others)
	if err != nil {
		return err
	}
	left := map[string]string{}
	var hidden []records.Move
	for _, file := range others {
		to := a.afterTheMoves(file)
		left[to] = file
		if isIgnored[file] {
			hidden = append(hidden, records.Move{From: file, To: to})
		}
	}
	if len(hidden) == 0 {
		return nil
	}
	rules, err := w.rulesOver(hidden, after, left)
	if err != nil {
		return err
	}
	if err := w.refuseNoLongerIgnored(hidden, rules); err != nil {
		return stuck{err}
	}
	return nil
}

// refuseSolvedWithTheRuleLost refuses a merge that the person solved without a rule that a commit had, when git would
// see without it what it ignored beside the code of a spike: the next write would commit it, and send it.
func (w writer) refuseSolvedWithTheRuleLost(commit string) error {
	answer, err := w.run(nil, "ls-files", "--others", "-z")
	if err != nil {
		return err
	}
	code := slices.DeleteFunc(split(answer), func(file string) bool { return !records.IsCode(inProject(file)) })
	if len(code) == 0 {
		return nil
	}
	had, err := w.entriesOf(commit)
	if err != nil {
		return err
	}
	rules, objects := map[string]string{}, map[string]string{}
	for file, entry := range had {
		if mode, object, _ := strings.Cut(entry, " "); path.Base(file) == ".gitignore" && strings.HasPrefix(mode, "100") {
			objects[file] = object
		}
	}
	if err := w.addTexts(rules, objects); err != nil {
		return err
	}
	were, err := w.ignoredBy(rules, code)
	if err != nil {
		return err
	}
	ignored, err := w.ignoredCode(were)
	if err != nil {
		return err
	}
	seen := slices.DeleteFunc(were, func(file string) bool { return slices.Contains(ignored, file) })
	if len(seen) == 0 {
		return nil
	}
	return fmt.Errorf("the merge was solved without the rule by which git ignored files of a spike: %s; nothing was changed; "+
		"put the rule back in the .gitignore of the spike, or move them out of the spike, and run xp sync", w.paths(seen))
}

// finishMerge looks at a merge that the person concluded with git, and not with xp sync.
func (w writer) finishMerge() error {
	kept, err := os.ReadFile(w.git(mergeFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, open := os.Stat(w.git(mergeHead)); err != nil || open == nil {
		return err
	}
	before, merged, _ := strings.Cut(string(kept), " ")
	isDone, err := w.isInside(merged, "HEAD")
	if err != nil {
		return err
	}
	if isDone {
		if err := w.refuseSolvedWithTheRuleLost(before); err != nil {
			return err
		}
	}
	return os.Remove(w.git(mergeFile))
}

func (w writer) hiddenAmong(files []string) (map[string]bool, error) {
	code := slices.DeleteFunc(slices.Clone(files), func(file string) bool { return !records.IsCode(inProject(file)) })
	ignored, err := w.ignoredCode(code)
	found := map[string]bool{}
	for _, file := range ignored {
		found[file] = true
	}
	return found, err
}

func (e entries) spikes() map[string]bool {
	found := map[string]bool{}
	for file := range e {
		if inside := inProject(file); records.IsCode(inside) || records.FileAt(path.Dir(inside)) == inside {
			found[strings.TrimSuffix(file, inside)+strings.Join(strings.Split(inside, "/")[:3], "/")] = true
		}
	}
	return found
}

func (e entries) spikesOutOf(after entries) []string {
	stay := after.spikes()
	return slices.DeleteFunc(slices.Sorted(maps.Keys(e.spikes())), func(spike string) bool { return stay[spike] })
}

func (a advance) afterTheMoves(file string) string {
	for _, move := range a.Moves {
		if inPath(file, move.From) {
			file = move.To + strings.TrimPrefix(file, move.From)
		}
	}
	return file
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
			} else if here := cmp.Or(left[rule], rule); left[rule] != "" {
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

// removeEmptied removes each folder that has no file at all, which would be a broken record.
func (w writer) removeEmptied(places []string) error {
	for _, place := range places {
		var folders []string
		err := filepath.WalkDir(w.Path(place), func(file string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				folders = nil
				return cmp.Or(err, fs.SkipAll)
			}
			folders = append(folders, file)
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, folder := range slices.Backward(folders) {
			_ = os.Remove(folder)
		}
	}
	return nil
}
