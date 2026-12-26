package gitstore

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type merged struct {
	entries
	stages stages
	inTwo  []string
	// What each host started without seeing the other.
	started []AlreadyStarted
}

// merge joins two sides path by path. An item is paired by its type and its number, and never by what it
// says: git takes two files for one when they are alike, and would put in one what was written in the other.
func (w writer) merge(base, ours, theirs entries) (merged, error) {
	m := merged{entries: entries{}, stages: stages{}}
	sides := [3]entries{maps.Clone(base), maps.Clone(ours), maps.Clone(theirs)}
	twice := putTogether(sides)
	files := map[string]bool{}
	for _, side := range sides {
		for file := range side {
			files[file] = true
		}
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		joined, clean, err := m.mergeFile(w, file, sides[0][file], sides[1][file], sides[2][file])
		if err != nil {
			return m, err
		}
		if joined != "" {
			m.entries[file] = joined
		}
		if !clean {
			m.stages.add(file, sides[0][file], sides[1][file], sides[2][file])
		}
	}
	for _, move := range twice {
		m.showInTwo(move, sides)
	}
	return m, m.refuseFileAndFolder()
}

// putTogether puts each item where it goes in the three versions, with all that is in its folder, so that
// one side may move it and the other change it. It answers those that each side moved to another place, as
// the place they have here, where they were put, and the one they have there.
func putTogether(sides [3]entries) (twice []records.Move) {
	var places [3]map[string][]string
	for n, side := range sides {
		places[n] = side.places()
	}
	for _, item := range slices.Sorted(maps.Keys(places[0])) {
		place, isOne := onePlace(item, places)
		if !isOne {
			continue
		}
		base, ours, theirs := place[0], place[1], place[2]
		to := ours
		if ours == "" || ours == base && theirs != "" {
			to = theirs
		}
		if to == "" {
			continue
		}
		for n, from := range place {
			if from != "" && from != to {
				sides[n].move(records.Move{From: from, To: to})
			}
		}
		if theirs != "" && theirs != base && theirs != to {
			twice = append(twice, records.Move{From: to, To: theirs})
		}
	}
	return twice
}

// onePlace answers where the item is in each version, or nothing where it is not; one that somebody copied
// to a second place is in no place that can be told.
func onePlace(item string, places [3]map[string][]string) (place [3]string, isOne bool) {
	for n := range places {
		switch found := places[n][item]; len(found) {
		case 0:
		case 1:
			place[n] = found[0]
		default:
			return place, false
		}
	}
	return place, true
}

// places answers where each item is, by the path that it would have with no iteration; there is more than
// one when somebody copied it.
func (e entries) places() map[string][]string {
	found := map[string][]string{}
	for file := range e {
		inside := inProject(file)
		item := records.RecordOf(inside)
		if item == "" || item == inside {
			continue
		}
		parts := strings.Split(inside, "/")
		project := strings.TrimSuffix(file, inside) + parts[0]
		name, place := path.Join(project, item), path.Join(project, parts[1], item)
		if !slices.Contains(found[name], place) {
			found[name] = append(found[name], place)
		}
	}
	return found
}

// showInTwo leaves what was joined in both places, for the person to take it out of one.
func (m *merged) showInTwo(move records.Move, sides [3]entries) {
	for rest, joined := range m.in(move.From) {
		here, there := move.From+rest, move.To+rest
		m.entries[there] = joined
		delete(m.stages, here)
		m.stages.add(here, sides[0][here], sides[1][here], "")
		m.stages.add(there, sides[0][here], "", sides[2][here])
	}
	m.inTwo = append(m.inTwo, move.From, move.To)
}

func (m merged) refuseFileAndFolder() error {
	for _, file := range slices.Sorted(maps.Keys(m.entries)) {
		for parent := path.Dir(file); parent != "."; parent = path.Dir(parent) {
			if m.entries[parent] != "" {
				return stuck{fmt.Errorf("%s is a file on one host and a folder on another, so nothing arrives; give another name to the one here, and run xp sync", parent)}
			}
		}
	}
	return nil
}

// mergeFile answers the mode and the object of the joined file, with the marks of git where both sides
// changed the same; of what is no text, or was taken out of one side, it is what there is.
func (m *merged) mergeFile(w writer, file, base, ours, theirs string) (joined string, clean bool, err error) {
	switch {
	case ours == theirs || theirs == base:
		return ours, true, nil
	case ours == base:
		return theirs, true, nil
	case ours == "":
		return theirs, false, nil
	}
	if theirs == "" || !strings.HasPrefix(ours, "100") || !strings.HasPrefix(theirs, "100") {
		return ours, false, nil
	}
	mode, _, _ := strings.Cut(ours, " ")
	if strings.HasPrefix(base, mode) {
		mode, _, _ = strings.Cut(theirs, " ")
	}
	var objects []string
	for _, version := range []string{base, ours, theirs} {
		_, object, _ := strings.Cut(version, " ")
		objects = append(objects, object)
	}
	texts, err := w.contents(objects)
	if err != nil {
		return "", false, err
	}
	// Nobody wrote the default, so one that a person wrote, or that another version of xp has, takes its place; but what an
	// earlier release wrote gives way to everything.
	if base == "" && isEarlierDefault(file, texts[1]) {
		return theirs, true, nil
	}
	if base == "" && isEarlierDefault(file, texts[2]) {
		return ours, true, nil
	}
	if base == "" && isDefault(file, texts[1]) {
		return theirs, true, nil
	}
	if base == "" && isDefault(file, texts[2]) {
		return ours, true, nil
	}
	if slices.ContainsFunc(texts, isBinary) {
		return ours, false, nil
	}
	if file == records.ModelFile {
		if later, isModel := w.joinModels(texts[1], texts[2]); isModel {
			object, err := w.run(later.Content(), "hash-object", "-w", "--stdin")
			return mode + " " + strings.TrimSpace(object), true, err
		}
	}
	m.findLostStart(file, texts)
	var content []byte
	if records.RecordOf(inProject(file)) != "" && strings.HasSuffix(file, ".md") {
		content, clean, err = records.Join(texts[0], texts[1], texts[2], w.mergeLines)
	} else {
		var text string
		text, clean, err = w.mergeLines(string(texts[0]), string(texts[1]), string(texts[2]))
		content = []byte(text)
	}
	if err != nil {
		return "", false, err
	}
	object, err := w.run(content, "hash-object", "-w", "--stdin")
	return mode + " " + strings.TrimSpace(object), clean, err
}

func (m *merged) findLostStart(file string, texts [][]byte) {
	inside := inProject(file)
	itemType, number, isItem := records.ItemOf(inside)
	if !isItem {
		return
	}
	if lost, isLost := records.LostStart(texts[0], texts[1], texts[2]); isLost {
		label, _, _ := strings.Cut(inside, "/")
		m.started = append(m.started, AlreadyStarted{
			Project: strings.TrimSuffix(file, inside) + label, Type: itemType, Number: number, On: lost.On, By: lost.By, At: lost.At, Holder: lost.Holder,
			Became: lost.Became, BecameHere: lost.Here, Undone: lost.Undone,
		})
	}
}

func (w writer) mergeLines(base, ours, theirs string) (text string, clean bool, err error) {
	apart, err := os.MkdirTemp(w.git(), "xp-merge-")
	if err != nil {
		return "", false, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(apart)) }()
	var files []string
	for n, content := range []string{ours, base, theirs} {
		files = append(files, filepath.Join(apart, strconv.Itoa(n)))
		if err := os.WriteFile(files[n], []byte(content), 0o600); err != nil {
			return "", false, err
		}
	}
	text, err = w.run(nil, append([]string{"-c", "merge.conflictStyle=merge", "merge-file", "-p", "-L", "this host", "-L", "before", "-L", "another host"}, files...)...)
	// The code is how many conflicts there are.
	if failure, failed := errors.AsType[gitFailure](err); failed && failure.code < 128 {
		return failure.output, false, nil
	}
	return text, err == nil, err
}
