package gitstore

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// numbered names an item wherever it is in its project.
type numbered struct {
	project, itemType string
	number            int
}

func (e entries) items() map[numbered]string {
	found := map[numbered]string{}
	for file := range e {
		inside := inProject(file)
		if itemType, number, isItem := records.ItemOf(inside); isItem {
			label, _, _ := strings.Cut(inside, "/")
			found[numbered{strings.TrimSuffix(file, inside) + label, itemType, number}] = file
		}
	}
	return found
}

// undoneIn answers what this host did to an item that another, which had not seen it, had concluded: the
// conclusion stayed in a join made there, so it is known here only when that join arrives.
func (w writer) undoneIn(at position) ([]AlreadyStarted, error) {
	if at.head == "" {
		return nil, nil
	}
	joins, err := w.ask("rev-list", "--merges", "--parents", at.tip, "^"+at.head)
	if err != nil || joins == "" {
		return nil, err
	}
	here, err := w.madeHere()
	if err != nil {
		return nil, err
	}
	var all []AlreadyStarted
	for line := range strings.Lines(joins) {
		commits := strings.Fields(line)
		undone, err := w.undoneBy(commits[0], commits[1], commits[2], here)
		if err != nil {
			return nil, err
		}
		all = append(all, undone...)
	}
	return all, nil
}

func (w writer) undoneBy(join, ours, theirs string, here map[string]bool) ([]AlreadyStarted, error) {
	brought, err := w.ask("rev-list", "--no-merges", theirs, "^"+ours)
	if err != nil {
		return nil, err
	}
	mine := slices.DeleteFunc(strings.Fields(brought), func(commit string) bool { return !here[commit] })
	if len(mine) == 0 {
		return nil, nil
	}
	base, err := w.ask("merge-base", ours, theirs)
	if err != nil {
		return nil, err
	}
	var sides [3]entries
	for n, commit := range []string{base, join, theirs} {
		if sides[n], err = w.entriesOf(commit); err != nil {
			return nil, err
		}
	}
	before, joined, other := sides[0].items(), sides[1].items(), sides[2].items()
	var all []AlreadyStarted
	for item, file := range other {
		versions := []string{sides[0][before[item]], sides[1][joined[item]], sides[2][file]}
		if versions[0] == "" || versions[1] == "" || versions[2] == versions[0] || versions[2] == versions[1] {
			continue
		}
		texts, err := w.textsOf(versions...)
		if err != nil {
			return nil, err
		}
		undone, became := records.UndoneThere(texts[0], texts[1], texts[2])
		if undone == "" {
			continue
		}
		isOfHere, err := w.wasDoneHere(item, texts[2], mine)
		if err != nil {
			return nil, err
		}
		if isOfHere {
			all = append(all, AlreadyStarted{Project: item.project, Type: item.itemType, Number: item.number, Became: became, Undone: undone})
		}
	}
	return all, nil
}

func (w writer) textsOf(entries ...string) ([][]byte, error) {
	var objects []string
	for _, entry := range entries {
		_, object, _ := strings.Cut(entry, " ")
		objects = append(objects, object)
	}
	return w.contents(objects)
}

// wasDoneHere looks among the commits of this host for the one that left the work on the item as it was there,
// whatever else was changed since.
func (w writer) wasDoneHere(item numbered, done []byte, mine []string) (bool, error) {
	for _, commit := range mine {
		var versions []string
		for _, side := range []string{commit + "^", commit} {
			held, err := w.entriesOf(side)
			if err != nil {
				return false, err
			}
			versions = append(versions, held[held.items()[item]])
		}
		texts, err := w.textsOf(versions...)
		if err != nil {
			return false, err
		}
		if records.IsTheSameWork(texts[1], done) && !records.IsTheSameWork(texts[0], done) {
			return true, nil
		}
	}
	return false, nil
}

// madeHere answers the commits that were made in this repository, and not fetched, as the log of its HEAD says.
func (w writer) madeHere() (map[string]bool, error) {
	content, err := os.ReadFile(w.git("logs/HEAD"))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("what was done on this host cannot be told: %w", err)
	}
	made := map[string]bool{}
	for line := range strings.Lines(string(content)) {
		commits, what, _ := strings.Cut(line, "\t")
		if fields := strings.Fields(commits); len(fields) > 1 && strings.HasPrefix(what, "commit") {
			made[fields[1]] = true
		}
	}
	return made, nil
}
