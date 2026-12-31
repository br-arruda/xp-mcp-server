package gitstore

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// entries are the files of a commit, by their paths, each as its mode and its object.
type entries map[string]string

func (w writer) entriesOf(commit string) (entries, error) {
	if commit == "" {
		return entries{}, nil
	}
	// With --format git quotes the paths, also with -z.
	answer, err := w.run(nil, "ls-tree", "-r", "-z", "--full-tree", commit)
	return entriesIn(answer), err
}

func entriesIn(answer string) entries {
	found := entries{}
	for line := range strings.SplitSeq(answer, "\x00") {
		if about, file, isEntry := strings.Cut(line, "\t"); isEntry {
			if fields := strings.Fields(about); len(fields) == 3 {
				found[file] = fields[0] + " " + fields[2]
			}
		}
	}
	return found
}

// numbersOf answers the numbers of a project, each with its place from the folder that holds the project.
func (e entries) numbersOf(project string) (iterations, items map[int]string) {
	var files []string
	for file := range e {
		if inPath(file, project) {
			files = append(files, strings.TrimPrefix(file, path.Dir(project)+"/"))
		}
	}
	return records.Numbered(files)
}

func (e entries) projects() []string {
	var found []string
	for _, file := range slices.Sorted(maps.Keys(e)) {
		project := path.Dir(file)
		if records.IterationAt(inProject(file)) > 0 {
			project = path.Dir(project)
		} else if path.Base(file) != "project.md" {
			continue
		}
		// What is inside a project is of it, as the code of a spike that has records of its own.
		if project != "." && !slices.ContainsFunc(found, func(outer string) bool { return inPath(project, outer) }) {
			found = append(slices.DeleteFunc(found, func(inner string) bool { return inPath(inner, project) }), project)
		}
	}
	return found
}

func (e entries) in(place string) entries {
	found := entries{}
	for file, object := range e {
		if inPath(file, place) {
			found[strings.TrimPrefix(file, place)] = object
		}
	}
	return found
}

func (e entries) move(move records.Move) {
	for rest, object := range e.in(move.From) {
		delete(e, move.From+rest)
		e[move.To+rest] = object
	}
}

// difference answers the lines of the index, as git update-index reads them, that make one the other.
func (e entries) difference(wanted entries) string {
	var out, in strings.Builder
	for file := range e {
		if wanted[file] == "" {
			fmt.Fprintf(&out, "0 %s\t%s\x00", noObject, file)
		}
	}
	for file, object := range wanted {
		if e[file] != object {
			fmt.Fprintf(&in, "%s\t%s\x00", object, file)
		}
	}
	return out.String() + in.String()
}

// renumbering gives another number to each record that was created here, and not sent yet, with the
// number of one that another host created.
type renumbering struct {
	writer
	base, ours, theirs entries
	// Of one project: the greatest number of each kind, here, there and in the folder.
	lastIteration, lastItem int

	moves []records.Move
	// The tree that has only the moves done.
	moved   string
	records []Renumbered
}

// It answers the commit that says the new numbers, or the one of this host when there is none.
func (w writer) renumber(at position, base string) (commit string, r renumbering, err error) {
	r = renumbering{writer: w}
	for commit, into := range map[string]*entries{base: &r.base, at.head: &r.ours, at.tip: &r.theirs} {
		if *into, err = w.entriesOf(commit); err != nil {
			return "", r, err
		}
	}
	before := maps.Clone(r.ours)
	for _, project := range r.ours.projects() {
		if err := r.renumberProject(project, base, at.tip); err != nil {
			return "", r, err
		}
	}
	if len(r.moves) == 0 {
		r.moved = at.head
		return at.head, r, nil
	}
	if r.moved, err = w.changeTree(at.head, before.difference(r.ours)); err != nil {
		return "", r, err
	}
	for _, project := range r.ours.projects() {
		if err := r.followNumbers(project); err != nil {
			return "", r, err
		}
	}
	tree, err := w.changeTree(at.head, before.difference(r.ours))
	if err != nil {
		return "", r, err
	}
	commit, err = w.commitTree(tree, r.message(), at.head)
	for n := range r.records {
		r.records[n].Changed.SHA = commit
	}
	return commit, r, err
}

func (r renumbering) message() string {
	var lines []string
	for _, record := range r.records {
		lines = append(lines, fmt.Sprintf("%s: %s %d is now %d, because another host created %d",
			path.Base(record.Project), record.Type, record.From, record.To, record.From))
	}
	if len(lines) == 1 {
		return lines[0]
	}
	return fmt.Sprintf("%d records have another number, because another host created theirs\n\n%s", len(lines), strings.Join(lines, "\n"))
}

func (r *renumbering) renumberProject(project, base, tip string) error {
	oldIterations, oldItems := r.base.numbersOf(project)
	ourIterations, _ := r.ours.numbersOf(project)
	theirIterations, theirItems := r.theirs.numbersOf(project)
	first := len(r.records)
	if err := r.findLast(project, theirIterations, theirItems); err != nil {
		return err
	}
	parent := path.Dir(project)
	for _, number := range slices.Sorted(maps.Keys(ourIterations)) {
		place := path.Join(parent, ourIterations[number])
		if oldIterations[number] != "" || theirIterations[number] == "" || r.ours[place] == r.theirs[place] {
			continue
		}
		r.lastIteration++
		r.give(project, "iteration", number, r.lastIteration, place, records.IterationPlace(place, r.lastIteration))
	}
	_, ourItems := r.ours.numbersOf(project)
	for _, number := range slices.Sorted(maps.Keys(ourItems)) {
		place, there := path.Join(parent, ourItems[number]), path.Join(parent, theirItems[number])
		if oldItems[number] != "" || theirItems[number] == "" || place == there && maps.Equal(r.ours.in(place), r.theirs.in(there)) {
			continue
		}
		r.lastItem++
		r.give(project, records.TypeAt(place), number, r.lastItem, place, records.ItemPlace(place, r.lastItem))
	}
	if len(r.records) == first {
		return nil
	}
	return r.findCreators(project, base, tip, r.records[first:])
}

func (r *renumbering) give(project, recordType string, from, to int, place, newPlace string) {
	move := records.Move{From: place, To: newPlace}
	r.ours.move(move)
	r.moves = append(r.moves, move)
	r.records = append(r.records, Renumbered{Project: project, Type: recordType, From: from, To: to})
}

// followNumbers gives the new numbers to what the items of this host depend on, and to the iteration where they are. What
// an item has as the base or the other host wrote it was meant for the other record.
func (r *renumbering) followNumbers(project string) error {
	iterations, numbers := map[int]int{}, map[int]int{}
	for _, record := range r.records {
		if record.Project != project {
			continue
		}
		if record.Type == "iteration" {
			iterations[record.From] = record.To
		} else {
			numbers[record.From] = record.To
		}
	}
	if len(iterations)+len(numbers) == 0 {
		return nil
	}
	parent := path.Dir(project)
	_, oldItems := r.base.numbersOf(project)
	_, items := r.ours.numbersOf(project)
	for _, number := range slices.Sorted(maps.Keys(items)) {
		file := path.Join(parent, records.FileAt(items[number]))
		ours, base := r.ours[file], r.base[path.Join(parent, records.FileAt(oldItems[number]))]
		if ours == "" || ours == base || ours == r.theirs[file] {
			continue
		}
		mode, object, _ := strings.Cut(ours, " ")
		_, old, _ := strings.Cut(base, " ")
		texts, err := r.contents([]string{old, object})
		if err != nil {
			return err
		}
		followed := records.FollowIteration(items[number], texts[0], records.FollowNumbers(texts[0], texts[1], numbers), iterations)
		if bytes.Equal(followed, texts[1]) {
			continue
		}
		written, err := r.run(followed, "hash-object", "-w", "--stdin")
		if err != nil {
			return err
		}
		r.ours[file] = mode + " " + strings.TrimSpace(written)
	}
	return nil
}

// The folder also has the numbers of what waits for a correction, and is in no commit.
func (r *renumbering) findLast(project string, theirIterations, theirItems map[int]string) error {
	here, err := records.Read(os.DirFS(filepath.Join(r.root, path.Dir(project))), path.Base(project))
	if err != nil {
		return err
	}
	r.lastIteration, r.lastItem = here.LastNumbers()
	for number := range theirIterations {
		r.lastIteration = max(r.lastIteration, number)
	}
	for number := range theirItems {
		r.lastItem = max(r.lastItem, number)
	}
	return nil
}

// findCreators looks for the first commit there that has each number, wherever the record went since.
func (r *renumbering) findCreators(project, base, tip string, renumbered []Renumbered) error {
	span := []string{tip}
	if base != "" {
		span = append(span, "^"+base)
	}
	log, err := r.run(nil, slices.Concat([]string{"log", "-z", "--no-renames", "--diff-filter=A", "--name-only", "--format=%x01%H"},
		span, []string{"--", project})...)
	if err != nil {
		return err
	}
	// The name of a file may have the mark of a commit, but none starts with it, as all are inside the project.
	for commit := range strings.SplitSeq(strings.TrimPrefix(log, "\x01"), "\x00\x01") {
		sha, files, _ := strings.Cut(commit, "\x00\n")
		added := entries{}
		for _, file := range split(files) {
			added[file] = file
		}
		iterations, items := added.numbersOf(project)
		for n := range renumbered {
			of := items
			if renumbered[n].Type == "iteration" {
				of = iterations
			}
			if of[renumbered[n].From] != "" {
				renumbered[n].Created.SHA = sha
			}
		}
	}
	return nil
}
