package core

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// NotAcceptedIn is what the person can correct in each file of a folder, by its path from there.
type NotAcceptedIn map[string]NotAccepted

func (n NotAcceptedIn) Error() string {
	var texts []string
	for _, file := range slices.Sorted(maps.Keys(n)) {
		for _, problem := range n[file] {
			texts = append(texts, records.Problem{Path: file, Line: problem.Line, Text: problem.Text}.Error())
		}
	}
	return strings.Join(texts, "\n")
}

// Edited is what was done in a folder, record by record.
type Edited struct {
	Project string         `json:"project"`
	Records []EditedRecord `json:"records"`
}

type EditedRecord struct {
	// A project has no number.
	Type      string `json:"type"`
	Number    int    `json:"number,omitempty"`
	Iteration int    `json:"iteration,omitempty"`
	// created, moved, deleted or changed
	Done string `json:"done"`
	// The parts that changed, also of what was moved.
	Changed string `json:"changed,omitempty"`
	// The file that the person wrote for a new item.
	From string `json:"from,omitempty"`
	Path string `json:"path"`

	file string
}

const (
	doneCreated = "created"
	doneMoved   = "moved"
	doneDeleted = "deleted"
	doneChanged = "changed"
)

// ChangeFolder writes all that is in saved and is not as it was read, or nothing. It deletes the items whose files
// are gone, so the person has to have been asked, with Gone. It refuses with NotAcceptedIn what the person can
// correct.
func (w Workspace) ChangeFolder(folder Folder, saved map[string]File) (Edited, error) {
	edited := Edited{Project: folder.Project, Records: []EditedRecord{}}
	var done []EditedRecord
	var created map[string]string
	err := w.write(folder.Project, folder.namedIn(saved), func(d *draft) error {
		f := folderDraft{draft: d, folder: folder, was: folder.whole(folder.Files), is: folder.whole(saved), refused: NotAcceptedIn{}, created: map[string]string{}}
		if err := f.plan(); err != nil {
			return err
		}
		done, created = f.done, f.created
		return nil
	}, func(project records.Project, now newNumbers) error {
		edited.Records = nil
		for _, record := range done {
			edited.Records = append(edited.Records, w.answerEdited(project, record, now))
		}
		return nil
	})
	if edited.Records == nil {
		edited.Records = []EditedRecord{}
	}
	return edited, ofFolder(err, folder, saved, created)
}

func (w Workspace) answerEdited(project records.Project, record EditedRecord, now newNumbers) EditedRecord {
	record.Number = now.of(record.Number, record.Type == iterationType)
	record.Iteration = now.ofIteration(record.Iteration)
	for _, iteration := range project.Iterations {
		if record.Type == iterationType && iteration.Number == record.Number {
			record.file = iteration.Path
		}
	}
	for _, item := range allItems(project) {
		if item.Type == record.Type && item.Number == record.Number {
			record.file = item.Path
		}
	}
	record.Path = w.pathOf(record.file)
	return record
}

// namedIn answers the numbers that the person had before them in what they changed.
func (f Folder) namedIn(saved map[string]File) named {
	var given named
	was, is := f.whole(f.Files), f.whole(saved)
	for _, edit := range itemEditsOf(was, is) {
		if edit.read == edit.saved && was[edit.read] == is[edit.saved] && len(codeOfEdit(edit, was, is)) == 0 {
			continue
		}
		for _, file := range []string{edit.read, edit.saved} {
			iteration, item := records.Place(file)
			given.iterations = append(given.iterations, iteration)
			if edit.read != "" {
				given.items = append(given.items, item)
			}
		}
	}
	for file := range was {
		if iteration, item := records.Place(file); item == "" && was[file] != is[file] {
			given.iterations = append(given.iterations, iteration)
		}
	}
	return given
}

// folderDraft has the files of a folder by their whole paths.
type folderDraft struct {
	*draft
	folder  Folder
	was, is map[string]File
	refused NotAcceptedIn
	done    []EditedRecord
	// Where the person put each new item, by the place that xp gave it.
	created  map[string]string
	messages []string
}

func (f *folderDraft) plan() error {
	edits := itemEditsOf(f.was, f.is)
	if err := f.refuseChangedMeanwhile(edits); err != nil {
		return err
	}
	var created []string
	steps := []func() error{f.changeOthers}
	for _, edit := range edits {
		if edit.read == "" {
			created = append(created, edit.saved)
			continue
		}
		steps = append(steps, func() error { return f.changeItem(edit) })
	}
	steps = append(steps, func() error { return f.create(created) })
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	if len(f.refused) > 0 {
		return f.refused
	}
	f.sayTogether()
	return nil
}

// refuse keeps what is wrong in a file, so that the person corrects all of them at once, and answers what they
// cannot correct there.
func (f *folderDraft) refuse(file string, err error) error {
	refused, corrects := errors.AsType[NotAccepted](err)
	if err != nil && !corrects {
		return err
	}
	if len(refused) > 0 {
		file = f.folder.short(file)
		f.refused[file] = append(f.refused[file], refused...)
	}
	return nil
}

// byTheRules makes of the refusal of a rule, which a person corrects in the folder, what is wrong in a file.
func byTheRules(err error) error {
	if _, byHand := errors.AsType[mustBeCorrected](err); err == nil || byHand {
		return err
	}
	return NotAccepted{{Text: err.Error()}}
}

// refuseChangedMeanwhile looks also at who is the record that receives something, because its number may be of another
// one now. What else changed in it stops nothing, because it is not written over.
func (f *folderDraft) refuseChangedMeanwhile(edits []itemEdit) error {
	var looked, receive []string
	for _, edit := range edits {
		code := codeOfEdit(edit, f.was, f.is)
		if edit.read != "" && (edit.read != edit.saved || f.was[edit.read] != f.is[edit.saved]) {
			looked = append(looked, edit.read)
		} else if len(code) > 0 {
			receive = append(receive, edit.read)
		}
		for _, one := range code {
			looked = append(looked, one.file)
		}
		if parts := strings.Split(edit.saved, "/"); edit.read == "" || edit.moved() {
			receive = append(receive, path.Join(parts[0], parts[1], "iteration.md"))
		}
	}
	for file := range f.was {
		if is, isThere := f.is[file]; isThere && !isItemFile(file) && !isCode(file) && is != f.was[file] {
			looked = append(looked, file)
		}
	}
	can, err := f.workspace.storeOf(f.project.Label).Executables(append(codeIn(looked), codeIn(receive)...))
	if err != nil {
		return err
	}
	isAsItWas := func(file string) bool { return f.isAsItWas(file, can) }
	isSameRecord := func(file string) bool { return f.isSameRecord(file, can) }
	changed := append(slices.DeleteFunc(looked, isAsItWas), slices.DeleteFunc(receive, isSameRecord)...)
	if len(changed) == 0 {
		return nil
	}
	slices.Sort(changed)
	return f.changedMeanwhile(slices.Compact(changed))
}

func (f *folderDraft) isSameRecord(file string, can map[string]bool) bool {
	now, err := fs.ReadFile(f.tree, file)
	created := createdAt(f.was[file].Text)
	if err != nil || created == "" {
		return f.isAsItWas(file, can)
	}
	is := records.Project{}.ItemWith(records.Item{}, now)
	return is.CreatedAt == created && is.Status != statusDeleted
}

// can says which of the code can be executed now.
func (f *folderDraft) isAsItWas(file string, can map[string]bool) bool {
	was, wasThere := f.was[file]
	now, err := fs.ReadFile(f.tree, file)
	return (err == nil) == wasThere && string(now) == was.Text &&
		(!isCode(file) || can[file] == was.Executable)
}

func (f *folderDraft) changedMeanwhile(files []string) error {
	text := "what you changed was also changed elsewhere since the folder was opened, and nothing was written over it:"
	for _, file := range files {
		text += "\n" + f.workspace.pathOf(file)
	}
	return errors.New(text)
}

func (f *folderDraft) changeItem(edit itemEdit) error {
	code := codeOfEdit(edit, f.was, f.is)
	content := f.is[edit.saved]
	if edit.read == edit.saved && content == f.was[edit.read] && len(code) == 0 {
		return nil
	}
	n := slices.IndexFunc(allItems(f.project), func(item records.Item) bool { return item.Path == edit.read })
	if n < 0 {
		return f.changedMeanwhile([]string{edit.read})
	}
	held := allItems(f.project)[n]
	if err := refuseBrokenItem(f.project, held); err != nil {
		return err
	}
	record := EditedRecord{Type: held.Type, Number: held.Number, Iteration: held.Iteration, Done: doneChanged}
	if edit.saved == "" {
		if err := f.delete(held); err != nil {
			return err
		}
		// As in any deletion, what is gone stays for who recovers the item.
		f.writeCode(slices.DeleteFunc(code, func(one fileEdit) bool { return !one.isThere }))
		record.Done = doneDeleted
		f.did(record)
		return nil
	}
	if err := f.refuse(edit.saved, f.refusalOfCode(held, code)); err != nil {
		return err
	}
	if content != f.was[edit.read] {
		if !edit.moved() {
			if err := f.refuse(edit.saved, byTheRules(refuseInsane(held, f.project.ItemWith(held, []byte(content.Text)).Priority))); err != nil {
				return err
			}
		}
		record.Changed = whatChanged(f.project, held.Path, []byte(f.was[edit.read].Text), []byte(content.Text))
		f.says(held.Path, record.Changed+" changed")
		if err := f.refuse(edit.saved, f.workspace.writeContent(f.draft, held, []byte(f.was[edit.read].Text), []byte(content.Text))); err != nil {
			return err
		}
	}
	if len(code) > 0 {
		f.writeCode(code)
		record.Changed = strings.TrimPrefix(record.Changed+", code", ", ")
		f.says(held.Path, record.Changed+" changed")
	}
	if edit.moved() {
		iteration, err := f.move(held, edit)
		if err != nil {
			return f.refuse(edit.saved, err)
		}
		record.Done, record.Iteration = doneMoved, iteration
		if record.Changed != "" {
			f.change.Message += ", " + record.Changed + " changed"
		}
	}
	f.did(record)
	return nil
}

func (f *folderDraft) refusalOfCode(held records.Item, code []fileEdit) error {
	var refused NotAccepted
	var files []string
	for _, one := range code {
		files = append(files, f.folder.short(one.file))
		if one.other != "" {
			refused = append(refused, records.Problem{Text: twoVersions(f.folder.short(one.file), f.folder.short(one.other), held.Number)})
		}
	}
	closed := refuseIfClosed(held)
	if closed == nil || len(code) == 0 {
		return refused
	}
	return NotAccepted{{Text: closed.Error() + ", nor does its code: put back, or take out, " + strings.Join(files, ", ")}}
}

func (f *folderDraft) writeCode(code []fileEdit) {
	for _, one := range code {
		if one.isThere {
			f.change.Files = append(f.change.Files, records.File{Path: one.file, Content: []byte(one.is.Text), Executable: &one.is.Executable})
		} else {
			f.change.Removed = append(f.change.Removed, one.file)
		}
	}
}

func (f *folderDraft) move(held records.Item, edit itemEdit) (iteration int, err error) {
	if err := refuseIfClosed(held); err != nil {
		return 0, byTheRules(err)
	}
	iteration, err = iterationOf(edit.saved)
	if err != nil {
		return 0, err
	}
	saved := f.project.ItemWith(held, []byte(f.is[edit.saved].Text))
	saved.Status = held.Status
	if err := refuseMove(f.project, saved, iteration); err != nil {
		return 0, byTheRules(err)
	}
	if err := refuseUnready(saved, iteration); err != nil {
		return 0, byTheRules(err)
	}
	// What the person saved, when it changed too, is already in the draft.
	written := slices.IndexFunc(f.change.Files, func(file records.File) bool { return file.Path == held.Path })
	if written < 0 {
		err = f.edit(held.Path, records.SetField("updated_at", now()))
	} else {
		f.change.Files[written].Content, err = f.project.Change(held.Path, f.change.Files[written].Content, records.SetField("updated_at", now()))
	}
	return iteration, errors.Join(err, f.moveTo(held, iteration))
}

func iterationOf(file string) (int, error) {
	iteration, _ := records.Place(file)
	return parsePlace(iteration)
}

func (f *folderDraft) create(files []string) error {
	numbers := f.numbersFor(files)
	for _, file := range files {
		record, err := f.createItem(file, numbers[file])
		if err := f.refuse(file, err); err != nil {
			return err
		}
		f.did(record)
	}
	return nil
}

// numbersFor gives to each file the number in its name, when no file of the project has it and no other file took it first.
func (f *folderDraft) numbersFor(files []string) map[string]int {
	numbers, used := map[string]int{}, map[int]bool{}
	_, last := f.project.LastNumbers()
	for _, file := range files {
		if number := records.NumberInName(path.Base(placeOf(file))); number > 0 && !used[number] && !f.project.IsTaken(number) {
			numbers[file], used[number], last = number, true, max(last, number)
		}
	}
	for _, file := range files {
		if numbers[file] == 0 {
			last++
			numbers[file] = last
		}
	}
	return numbers
}

func (f *folderDraft) createItem(file string, number int) (EditedRecord, error) {
	iteration, err := iterationOf(file)
	if err != nil {
		return EditedRecord{}, err
	}
	if err := refuseNotOpen(f.project, iteration); err != nil {
		return EditedRecord{}, byTheRules(err)
	}
	itemType := storyType
	switch {
	case isSpike(file):
		itemType = spikeType
	case records.NumberInName(path.Base(file)) > 0:
		itemType = records.TypeAt(file)
	}
	itemFile, err := f.project.ItemFile(iteration, itemType, number)
	if err != nil {
		return EditedRecord{}, err
	}
	item := records.Item{Path: itemFile, Type: itemType, Number: number, Iteration: iteration}
	content, problems := f.project.NewItemFile(item.Path, []byte(f.is[file].Text), now())
	refused := slices.Concat(fieldsOfXP([]byte(f.is[file].Text)), problems)
	if len(refused) > 0 {
		return EditedRecord{}, refused
	}
	written := f.project.ItemWith(item, content)
	if written.IsUnplanned() && written.Priority == insanePriority {
		return EditedRecord{}, NotAccepted{{Text: insaneIsPlanned + "; save it in the folder of one"}}
	}
	if err := f.refuseNoPermalink(records.Item{}, written, f.is[file].Text); err != nil {
		return EditedRecord{}, err
	}
	if err := f.workspace.refuseOldDependencies(f.project.Label, records.Item{}, written); err != nil {
		return EditedRecord{}, err
	}
	edits := append(editsOfCriteria(records.Item{}, written), editOfBlockedAt(records.Item{}, written.Blocked, written.CreatedAt))
	if written.Code != "" {
		edits = append(edits, editOfCode(f.project, item, written.Code))
	}
	if content, err = f.project.Change(item.Path, content, edits...); err != nil {
		return EditedRecord{}, err
	}
	f.change.Files = append(f.change.Files, records.File{Path: item.Path, Content: content})
	if isSpike(file) {
		f.createCode(path.Dir(file)+"/", path.Dir(item.Path)+"/")
	}
	f.created[placeOf(item.Path)] = placeOf(file)
	f.says(item.Path, doneCreated)
	return EditedRecord{Type: itemType, Number: number, Iteration: iteration, Done: doneCreated, From: f.folder.short(file)}, nil
}

func (f *folderDraft) createCode(from, to string) {
	for _, file := range slices.Sorted(maps.Keys(f.is)) {
		content := f.is[file]
		if rest, isIn := strings.CutPrefix(file, from); isIn && rest != spikeReport {
			f.change.Files = append(f.change.Files, records.File{Path: to + rest, Content: []byte(content.Text), Executable: &content.Executable})
		}
	}
}

// A copy of another item has its dates, which are written again, and may be of one that is not pending.
func fieldsOfXP(content []byte) NotAccepted {
	var refused NotAccepted
	for _, change := range records.FieldsChanged([]byte("---\nstatus: pending\n---\n"), content) {
		if _, ofXP := writtenByXP[change.Name]; ofXP && change.Line > 0 && change.Name != "created_at" && change.Name != "updated_at" {
			refused = append(refused, records.Problem{Line: change.Line, Text: fmt.Sprintf("a new item is pending, and xp writes the field %q; take it out", change.Name)})
		}
	}
	return refused
}

var writtenInIterationByXP = map[string]string{
	"status": "xp close iteration %d", "closed_at": "xp close iteration %d", "ending": "xp close iteration %d",
	"reason": "xp close iteration --reason <reason> %d", "created_at": "", "updated_at": "",
}

// changeOthers is for the files of the project and of its iterations. One that is gone was brought back, or is left
// as it is.
func (f *folderDraft) changeOthers() error {
	for _, file := range slices.Sorted(maps.Keys(f.is)) {
		was, wasThere := f.was[file]
		if isItemFile(file) || isCode(file) || wasThere && was == f.is[file] {
			continue
		}
		if err := f.refuse(file, f.changeOther(file, wasThere, []byte(was.Text), []byte(f.is[file].Text))); err != nil {
			return err
		}
	}
	return nil
}

func (f *folderDraft) changeOther(file string, wasThere bool, was, is []byte) error {
	if !wasThere {
		return NotAccepted{{Text: `an iteration is created with "xp create iteration <title>"; take this file out`}}
	}
	if err := f.refuseBroken(file); err != nil {
		return err
	}
	if _, err := f.project.Body(file, is); err != nil {
		problem, _ := errors.AsType[records.Problem](err)
		return NotAccepted{problem}
	}
	record := EditedRecord{Type: "project", Done: doneChanged, Changed: whatChanged(f.project, file, was, is), file: file}
	refused := settingsChanged(was, is)
	if file != f.project.Path {
		number, err := iterationOf(file)
		if err != nil {
			return err
		}
		held, err := findIteration(f.project, number)
		if err != nil {
			return err
		}
		record.Type, record.Number = iterationType, number
		refused = refusedInIteration(held, was, is)
	}
	if refused = slices.Concat(refused, f.project.ProblemsWith(file, is)); len(refused) > 0 {
		return refused
	}
	if file != f.project.Path && len(records.FieldsChanged(was, is)) > 0 {
		var err error
		if is, err = f.project.Change(file, is, records.SetField("updated_at", now())); err != nil {
			return err
		}
	}
	f.change.Files = append(f.change.Files, records.File{Path: file, Content: is})
	f.says(file, record.Changed+" changed")
	f.did(record)
	return nil
}

func refusedInIteration(held records.Iteration, was, is []byte) NotAccepted {
	refused := changesOfXP(writtenInIterationByXP, held.Number, was, is)
	if len(refused) == 0 && held.Status == statusClosed && len(records.FieldsChanged(was, is)) > 0 {
		refused = NotAccepted{{Text: fmt.Sprintf("iteration %d is closed since %s, and only its text still changes; put its title back", held.Number, LocalTime(held.ClosedAt))}}
	}
	return refused
}

func settingsChanged(was, is []byte) NotAccepted {
	var refused NotAccepted
	for _, change := range records.FieldsChanged(was, is) {
		refused = append(refused, records.Problem{Line: change.Line,
			Text: fmt.Sprintf(`the field %q is changed with "xp edit settings" alone; put it back as it was`, change.Name)})
	}
	return refused
}

func (f *folderDraft) did(record EditedRecord) {
	f.done = append(f.done, record)
	f.messages = append(f.messages, f.change.Message)
}

// The one message of many records names each of them in a line.
func (f *folderDraft) sayTogether() {
	if len(f.messages) < 2 {
		return
	}
	lines := make([]string, len(f.messages))
	for n, message := range f.messages {
		lines[n] = strings.TrimPrefix(message, f.project.Label+" ")
	}
	f.change.Message = fmt.Sprintf("%s: %d records changed together\n\n%s", strings.ReplaceAll(f.folder.place, "/", " "), len(lines), strings.Join(lines, "\n"))
}
