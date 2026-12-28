package core

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// File is what a person sees of a file in their editor, and what git keeps of it.
type File struct {
	Text string
	// Only the code of a spike has it.
	Executable bool
}

// Folder is the folder of a project, or of one of its iterations, with the content of each file by its path from
// there.
type Folder struct {
	Project string
	// It is 0 for the whole project.
	Iteration int
	Files     map[string]File
	// What is there and is no record, which is not among the files.
	Others []string

	place string
}

// ReadFolder leaves out what is deleted, and refuses a folder where something has to be corrected by hand first,
// as ReadItemFile does.
func (w Workspace) ReadFolder(project, iteration string) (folder Folder, err error) {
	err = w.read(project, func(project records.Project, tree fs.FS) error {
		folder = Folder{Project: project.Label, Files: map[string]File{}, place: project.Label}
		if iteration != "" {
			number, err := parseIterationNumber(iteration)
			if err != nil {
				return err
			}
			held, err := findIteration(project, number)
			if err != nil {
				return err
			}
			folder.Iteration, folder.place = number, path.Dir(held.Path)
		}
		if err := broken(project, func(file string) bool {
			return inFolder(folder.place)(file) || file == project.Path && project.Settings.Sections == nil
		}); err != nil {
			return w.withWholePaths(err)
		}
		return folder.readFrom(tree, placesOfDeleted(project), w.storeOf(project.Label))
	})
	return folder, err
}

// What git ignores stays only in its place, and nothing is said of it, as git does.
func (f *Folder) readFrom(tree fs.FS, deleted []string, store gitstore.Store) error {
	found, err := f.walk(tree, deleted)
	if err != nil {
		return err
	}
	ignored, err := store.Ignored(codeIn(found), nil)
	if err != nil {
		return err
	}
	can, err := store.Executables(codeIn(found))
	if err != nil {
		return err
	}
	for _, file := range found {
		if slices.Contains(ignored, file) {
			continue
		}
		content, err := fs.ReadFile(tree, file)
		if err != nil {
			return err
		}
		f.Files[f.short(file)] = File{Text: string(content), Executable: can[file]}
	}
	return nil
}

func codeIn(files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return !isCode(file) })
}

// walk answers the files of the records, and notes what else there is.
func (f *Folder) walk(tree fs.FS, deleted []string) (found []string, err error) {
	err = fs.WalkDir(tree, f.place, func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case slices.Contains(deleted, file):
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case entry.Name() == ".git":
			f.Others = append(f.Others, f.short(file))
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case entry.IsDir():
			return nil
		case records.RecordOf(file) == "" || !entry.Type().IsRegular():
			f.Others = append(f.Others, f.short(file))
			return nil
		}
		found = append(found, file)
		return nil
	})
	return found, err
}

func placesOfDeleted(project records.Project) []string {
	var places []string
	for _, item := range allItems(project) {
		if item.Status == statusDeleted {
			places = append(places, placeOf(item.Path))
		}
	}
	return places
}

// placeOf answers what is the item in its iteration or in the backlog: its file, or the folder of a spike.
func placeOf(file string) string {
	return path.Join(strings.SplitN(file, "/", 4)[:3]...)
}

func (f Folder) short(file string) string { return strings.TrimPrefix(file, f.place+"/") }

func (f Folder) whole(files map[string]File) map[string]File {
	all := map[string]File{}
	for file, content := range files {
		all[path.Join(f.place, file)] = content
	}
	return all
}

// What editors and git leave beside a file is no record, also in the folder of a spike.
var leftBeside = regexp.MustCompile(`(^|/)(\.git(/.*)?|[^/]*~|\.[^/]*\.sw[a-z]|\.#[^/]*|#[^/]*#|\.DS_Store)$`)

// RecordsIn answers, of what a person saved in the folder, what is a record and git does not ignore: what was there,
// each markdown file with fields or with the name of an item, and each folder whose README.md is one, with its code.
func (w Workspace) RecordsIn(f Folder, saved map[string]File) (map[string]File, error) {
	kept := f.records(saved)
	was, is := f.whole(f.Files), f.whole(kept)
	from, rules, places := placesBefore(was, is), map[string]string{}, map[string][]string{}
	var asked []string
	for _, file := range codeIn(slices.Collect(maps.Keys(is))) {
		before := file
		for folder, old := range from {
			if rest, isIn := strings.CutPrefix(file, folder+"/"); isIn {
				before = path.Join(old, rest)
			}
		}
		if path.Base(file) == ".gitignore" {
			rules[file], rules[before] = is[file].Text, is[file].Text
		}
		_, wasThere := was[file]
		if _, hadIt := was[before]; !wasThere && !hadIt {
			places[file] = []string{file, before}
			asked = append(asked, file, before)
		}
	}
	ignored, err := w.storeOf(f.Project).Ignored(asked, rules)
	for file, both := range places {
		if slices.ContainsFunc(both, func(place string) bool { return slices.Contains(ignored, place) }) {
			delete(kept, f.short(file))
		}
	}
	return kept, err
}

// placesBefore answers, by the folder of each spike that was saved in another place or with another name, where it was.
func placesBefore(was, is map[string]File) map[string]string {
	before := map[string]string{}
	edits := itemEditsOf(was, is)
	for _, edit := range edits {
		if !isSpike(edit.read) {
			continue
		}
		if saved := cmp.Or(edit.saved, renamedTo(edit.read, edits, was, is)); saved != "" && saved != edit.read {
			before[path.Dir(saved)] = path.Dir(edit.read)
		}
	}
	return before
}

func (f Folder) records(saved map[string]File) map[string]File {
	kept, whole := map[string]File{}, f.whole(saved)
	for file, content := range saved {
		_, wasThere := f.Files[file]
		if wasThere || !leftBeside.MatchString(file) && f.isRecord(whole, path.Join(f.place, file)) {
			content.Executable = content.Executable && isCode(path.Join(f.place, file))
			kept[file] = content
		}
	}
	return kept
}

func (f Folder) isRecord(saved map[string]File, file string) bool {
	iteration, _ := records.Place(file)
	label, _, _ := strings.Cut(file, "/")
	itsFile := path.Join(label, iteration, "iteration.md")
	if file == itsFile || iteration != records.Backlog && records.RecordOf(itsFile) == "" {
		return file == itsFile
	}
	place, itemFile := placeOf(file), file
	if strings.HasPrefix(path.Base(place), ".") {
		return false
	}
	if file != place {
		itemFile = path.Join(place, spikeReport)
		if _, wasThere := f.Files[f.short(itemFile)]; wasThere {
			return true
		}
	}
	content, isThere := saved[itemFile]
	return isThere && path.Ext(itemFile) == ".md" && (strings.HasPrefix(content.Text, "---") || records.NumberInName(path.Base(place)) > 0)
}

const spikeReport = "README.md"

func isItemFile(file string) bool {
	parts := strings.Split(file, "/")
	return len(parts) == 3 && parts[2] != "iteration.md" || len(parts) == 4 && parts[3] == spikeReport
}

// itemEdit has where the file of an item was when the folder was read and where it was saved: the first is empty
// for a new item, and the second for one that is gone.
type itemEdit struct{ read, saved string }

func (e itemEdit) moved() bool { return e.read != "" && e.saved != "" && e.read != e.saved }

// itemEditsOf takes the files by their whole paths. A file that left its iteration and is in another place is one item that
// moved.
func itemEditsOf(read, saved map[string]File) []itemEdit {
	var edits []itemEdit
	var taken []string
	for _, file := range slices.Sorted(maps.Keys(read)) {
		if !isItemFile(file) {
			continue
		}
		edit := itemEdit{read: file}
		if _, isThere := saved[file]; isThere {
			edit.saved = file
		} else if edit.saved = inAnotherIteration(file, read, saved); edit.saved != "" {
			taken = append(taken, edit.saved)
		}
		edits = append(edits, edit)
	}
	for _, file := range slices.Sorted(maps.Keys(saved)) {
		if _, wasThere := read[file]; isItemFile(file) && !wasThere && !slices.Contains(taken, file) {
			edits = append(edits, itemEdit{saved: file})
		}
	}
	return edits
}

func inAnotherIteration(file string, read, saved map[string]File) string {
	name := strings.SplitN(file, "/", 3)[2]
	for _, other := range slices.Sorted(maps.Keys(saved)) {
		if _, wasThere := read[other]; !wasThere && isItemFile(other) && strings.SplitN(other, "/", 3)[2] == name {
			return other
		}
	}
	return ""
}

// Gone is a record that was read and was not saved, or a part of one.
type Gone struct {
	Files []string
	// The item whose file is gone; with no type, the files are of an iteration or of the project, which are only
	// brought back.
	Type   string
	Number int
	// The files are of the code of the spike, whose report is still there.
	IsCode bool
	// The file that was saved with the content of the one that is gone, and that nothing else explains.
	RenamedTo string
}

// Gone answers what the person has to be asked about before ChangeFolder, which deletes it.
func (f Folder) Gone(saved map[string]File) []Gone {
	was, is := f.whole(f.Files), f.whole(saved)
	edits := itemEditsOf(was, is)
	var all []Gone
	for _, file := range slices.Sorted(maps.Keys(was)) {
		if _, isThere := is[file]; !isThere && !isItemFile(file) && !isCode(file) {
			all = append(all, Gone{Files: []string{f.short(file)}})
		}
	}
	for _, edit := range edits {
		if edit.read == "" {
			continue
		}
		itemType, number, _ := records.ItemOf(edit.read)
		gone := Gone{Type: itemType, Number: number, IsCode: edit.saved != ""}
		if edit.saved == "" {
			gone.Files = append(gone.Files, f.short(edit.read))
			gone.RenamedTo = f.short(renamedTo(edit.read, edits, was, is))
		}
		for _, code := range codeOfEdit(edit, was, is) {
			if !code.isThere {
				gone.Files = append(gone.Files, f.short(code.file))
			}
		}
		if len(gone.Files) > 0 {
			all = append(all, gone)
		}
	}
	return all
}

func isCode(file string) bool { return strings.Count(file, "/") > 2 && !isItemFile(file) }

// renamedTo knows the file by its content, or by when xp created the item, which it writes to the millisecond.
func renamedTo(gone string, edits []itemEdit, was, is map[string]File) string {
	for _, edit := range edits {
		if edit.read != "" || isSpike(edit.saved) != isSpike(gone) {
			continue
		}
		created := createdAt(was[gone].Text)
		if is[edit.saved] == was[gone] || strings.Contains(created, "T") && createdAt(is[edit.saved].Text) == created {
			return edit.saved
		}
	}
	return ""
}

func isSpike(itemFile string) bool { return path.Base(itemFile) == spikeReport }

func createdAt(content string) string {
	return records.Project{}.ItemWith(records.Item{}, []byte(content)).CreatedAt
}

// BroughtBack answers what was saved with what is gone as it was, or with its own name again. It refuses to put one
// version of a file over another.
func (f Folder) BroughtBack(gone Gone, saved map[string]File) (map[string]File, error) {
	all := maps.Clone(saved)
	if gone.RenamedTo != "" {
		from, to := gone.RenamedTo, gone.Files[0]
		if path.Base(to) == spikeReport {
			from, to = path.Dir(from)+"/", path.Dir(to)+"/"
		}
		for file, content := range saved {
			if rest, isIn := strings.CutPrefix(file, from); isIn {
				if there, isThere := saved[to+rest]; isThere && there != content {
					return nil, errors.New(twoVersions(file, to+rest, gone.Number))
				}
				delete(all, file)
				all[to+rest] = content
			}
		}
	}
	for _, file := range gone.Files {
		if _, isThere := all[file]; !isThere {
			all[file] = f.Files[file]
		}
	}
	return all, nil
}

func twoVersions(one, other string, spike int) string {
	return fmt.Sprintf("%s and %s are the same file of spike %d, which moves whole, and they are not the same; leave only one of them", one, other, spike)
}

// fileEdit is a file of the code of a spike, named as it was read.
type fileEdit struct {
	file              string
	was, is           File
	wasThere, isThere bool
	// Where the person saved another version of it, in a spike that moved.
	other string
}

// codeOfEdit answers what changed in the code beside the report. The code that the person left where the report
// was goes with it, because a spike moves whole.
func codeOfEdit(edit itemEdit, was, is map[string]File) []fileEdit {
	if !isSpike(edit.read) {
		return nil
	}
	from := path.Dir(edit.read) + "/"
	code := map[string]fileEdit{}
	note := func(files map[string]File, folder string, change func(*fileEdit, File)) {
		for file, content := range files {
			if rest, isIn := strings.CutPrefix(file, folder); isIn && rest != spikeReport {
				one := code[rest]
				one.file = from + rest
				change(&one, content)
				code[rest] = one
			}
		}
	}
	note(was, from, func(one *fileEdit, content File) { one.was, one.wasThere = content, true })
	saved := func(one *fileEdit, content File) { one.is, one.isThere = content, true }
	note(is, from, saved)
	if edit.moved() {
		to := path.Dir(edit.saved) + "/"
		note(is, to, func(one *fileEdit, content File) {
			if one.isThere && one.is != content {
				one.other = to + strings.TrimPrefix(one.file, from)
			}
			saved(one, content)
		})
	}
	var changed []fileEdit
	for _, name := range slices.Sorted(maps.Keys(code)) {
		if one := code[name]; one.was != one.is || one.wasThere != one.isThere || one.other != "" {
			changed = append(changed, one)
		}
	}
	return changed
}
