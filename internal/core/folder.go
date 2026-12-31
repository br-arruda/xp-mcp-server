package core

import (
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

// Folder has the content of the files of a project, or only of those of one of its iterations, each by its path from the
// folder of the project.
type Folder struct {
	Project string
	// It is 0 for the whole project.
	Iteration int
	Files     map[string]File
	// What is there and is no record, which is not among the files.
	Others []string
}

// ReadFolder leaves out what is deleted, and refuses a folder where something has to be corrected by hand first,
// as ReadItemFile does.
func (w Workspace) ReadFolder(project, iteration string) (folder Folder, err error) {
	err = w.read(project, func(project records.Project, tree fs.FS) error {
		folder = Folder{Project: project.Label, Files: map[string]File{}}
		places, concerns := []string{project.Label}, func(string) bool { return true }
		if iteration != "" {
			number, err := parseIterationNumber(iteration)
			if err != nil {
				return err
			}
			held, err := findIteration(project, number)
			if err != nil {
				return err
			}
			folder.Iteration, places, concerns = number, []string{held.Path}, mayBeOf(project, held)
			for _, item := range held.Items {
				places = append(places, placeOf(item.Path))
			}
		}
		if err := broken(project, func(file string) bool {
			return concerns(file) || file == project.Path && project.Settings.Sections == nil
		}); err != nil {
			return w.withWholePaths(err)
		}
		return folder.readFrom(tree, places, placesOfDeleted(project), w.storeOf(project.Label))
	})
	return folder, err
}

// What git ignores stays only in its place, and nothing is said of it, as git does.
func (f *Folder) readFrom(tree fs.FS, places, deleted []string, store gitstore.Store) error {
	found, err := f.walk(tree, places, deleted)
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
func (f *Folder) walk(tree fs.FS, places, deleted []string) (found []string, err error) {
	look := func(file string, entry fs.DirEntry, err error) error {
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
	}
	for _, place := range places {
		if err := fs.WalkDir(tree, place, look); err != nil {
			return nil, err
		}
	}
	return found, nil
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

// placeOf answers what is the item in the folder of its type: its file, or the folder of a spike.
func placeOf(file string) string {
	parts := strings.Split(file, "/")
	return path.Join(parts[:min(3, len(parts))]...)
}

func (f Folder) short(file string) string { return strings.TrimPrefix(file, f.Project+"/") }

func (f Folder) whole(files map[string]File) map[string]File {
	all := map[string]File{}
	for file, content := range files {
		all[path.Join(f.Project, file)] = content
	}
	return all
}

// What editors and git leave beside a file is no record, also in the folder of a spike.
var leftBeside = regexp.MustCompile(`(^|/)(\.git(/.*)?|[^/]*~|\.[^/]*\.sw[a-z]|\.#[^/]*|#[^/]*#|\.DS_Store)$`)

// RecordsIn answers, of what a person saved in the folder, what is a record and git does not ignore: what was there,
// each markdown file with fields or with the name of a record, and each folder whose README.md is one, with its code.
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

// placesBefore answers, by the folder of each spike that was saved with another name, where it was.
func placesBefore(was, is map[string]File) map[string]string {
	before := map[string]string{}
	edits := itemEditsOf(was, is)
	for _, edit := range edits {
		if edit.saved != "" || !isSpike(edit.read) {
			continue
		}
		if saved := renamedTo(edit.read, edits, was, is); saved != "" {
			before[path.Dir(saved)] = path.Dir(edit.read)
		}
	}
	return before
}

func (f Folder) records(saved map[string]File) map[string]File {
	kept, whole := map[string]File{}, f.whole(saved)
	for file, content := range saved {
		_, wasThere := f.Files[file]
		if wasThere || !leftBeside.MatchString(file) && f.isRecord(whole, path.Join(f.Project, file)) {
			content.Executable = content.Executable && isCode(path.Join(f.Project, file))
			kept[file] = content
		}
	}
	return kept
}

func (f Folder) isRecord(saved map[string]File, file string) bool {
	name := path.Base(placeOf(file))
	if strings.HasPrefix(name, ".") {
		return false
	}
	if isCode(file) {
		file = path.Join(placeOf(file), spikeReport)
		if _, wasThere := f.Files[f.short(file)]; wasThere {
			return true
		}
	}
	content, isThere := saved[file]
	isNamed := isItemFile(file) && records.NumberInName(name) > 0 || records.IterationAt(file) > 0
	return isThere && path.Ext(file) == ".md" && (strings.HasPrefix(content.Text, "---") || isNamed)
}

const spikeReport = "README.md"

// isItemFile is also of a new file, with any name.
func isItemFile(file string) bool {
	parts := strings.Split(file, "/")
	switch records.TypeIn(file) {
	case "":
		return false
	case spikeType:
		return len(parts) == 4 && parts[3] == spikeReport
	}
	return len(parts) == 3
}

// itemEdit has the file of an item, read and saved: the first is empty for a new item, and the second for one that is
// gone.
type itemEdit struct{ read, saved string }

// itemEditsOf takes the files by their whole paths.
func itemEditsOf(read, saved map[string]File) []itemEdit {
	var edits []itemEdit
	for _, file := range slices.Sorted(maps.Keys(read)) {
		if !isItemFile(file) {
			continue
		}
		edit := itemEdit{read: file}
		if _, isThere := saved[file]; isThere {
			edit.saved = file
		}
		edits = append(edits, edit)
	}
	for _, file := range slices.Sorted(maps.Keys(saved)) {
		if _, wasThere := read[file]; isItemFile(file) && !wasThere {
			edits = append(edits, itemEdit{saved: file})
		}
	}
	return edits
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

func isCode(file string) bool {
	return records.TypeIn(file) == spikeType && strings.Count(file, "/") > 2 && !isItemFile(file)
}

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
	return fmt.Sprintf("%s and %s are the same file of spike %d, and they are not the same; leave only one of them", one, other, spike)
}

// fileEdit is a file of the code of a spike, named as it was read.
type fileEdit struct {
	file              string
	was, is           File
	wasThere, isThere bool
}

// codeOfEdit answers what changed in the code beside the report.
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
	note(is, from, func(one *fileEdit, content File) { one.is, one.isThere = content, true })
	var changed []fileEdit
	for _, name := range slices.Sorted(maps.Keys(code)) {
		if one := code[name]; one.was != one.is || one.wasThere != one.isThere {
			changed = append(changed, one)
		}
	}
	return changed
}
