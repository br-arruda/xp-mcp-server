package core

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// ItemFile is a story, a spike or a bug with the file of it as it is, fields and text.
type ItemFile struct {
	Item    Item
	Content string
}

// ReadItemFile refuses a file that cannot be written before a person corrects it, so that nobody edits it
// for nothing.
func (w Workspace) ReadItemFile(name ItemName) (file ItemFile, err error) {
	err = w.read(name.Project, func(project records.Project, tree fs.FS) error {
		held, err := findItem(project, name)
		if err != nil {
			return err
		}
		if err := refuseBrokenItem(project, held); err != nil {
			return w.withWholePaths(err)
		}
		content, err := fs.ReadFile(tree, held.Path)
		if err != nil {
			return err
		}
		file.Content = string(content)
		file.Item, err = w.answerItem(project, held)
		return err
	})
	return file, err
}

// Without the names of the sections, what is in the file cannot be checked either.
func refuseBrokenItem(project records.Project, held records.Item) error {
	ofItem := ofNumber(project, held.Number)
	return broken(project, func(path string) bool {
		return ofItem(path) || path == project.Path && project.Settings.Sections == nil
	})
}

type FileChange struct {
	Project string
	Number  string
	// The content that was read, which is the version of the file.
	Read    string
	Content string
}

// ChangeItemFile refuses with NotAccepted what the person can correct in the content.
func (w Workspace) ChangeItemFile(change FileChange) (Item, error) {
	name := ItemName{Project: change.Project, Number: change.Number}
	item, err := w.writeItem(name, named{}, findItem, func(d *draft, held records.Item) error {
		if err := refuseBrokenItem(d.project, held); err != nil {
			return err
		}
		current, err := fs.ReadFile(d.tree, held.Path)
		if err != nil {
			return err
		}
		if string(current) != change.Read {
			return fmt.Errorf("%s %d changed since it was read, and nothing was changed; this is %s now:\n%s",
				held.Type, held.Number, w.pathOf(held.Path), strings.TrimSuffix(string(current), "\n"))
		}
		if err := w.writeContent(d, held, current, []byte(change.Content)); err != nil {
			return err
		}
		d.says(held.Path, whatChanged(d.project, held.Path, current, []byte(change.Content))+" changed")
		return nil
	})
	return item, OfText(err, change.Content)
}

func (w Workspace) writeContent(d *draft, held records.Item, current, content []byte) error {
	if err := refuseContent(d.project, held, current, content); err != nil {
		return err
	}
	edited := d.project.ItemWith(held, content)
	if err := byTheRules(refusePlan(d.project, held, edited)); err != nil {
		return err
	}
	if err := d.refuseNoPermalink(held, edited, string(content)); err != nil {
		return err
	}
	if err := w.refuseOldDependencies(d.project.Label, held, edited); err != nil {
		return err
	}
	if !reflect.DeepEqual(edited, held) {
		at := now()
		edits := append(editsOfCriteria(held, edited), editOfBlockedAt(held, edited.Blocked, at), records.SetField("updated_at", at))
		if edited.Code != "" && edited.Code != held.Code {
			edits = append(edits, editOfCode(d.project, held, edited.Code))
		}
		if tagsWereEdited(held.Path, current, content) {
			edit, err := editOfTags(edited.Tags)
			if err != nil {
				return err
			}
			edits = append(edits, edit)
		}
		var err error
		if content, err = d.project.Change(held.Path, content, edits...); err != nil {
			return err
		}
	}
	d.change.Files = append(d.change.Files, records.File{Path: held.Path, Content: content})
	return nil
}

// What a person wrote in another form is written as xp writes it, so that all the files have one.
func tagsWereEdited(file string, current, content []byte) bool {
	return slices.ContainsFunc(records.FieldsChanged(file, current, content), func(change records.FieldChange) bool { return change.Name == tagsField })
}

func (w Workspace) refuseOldDependencies(label string, held, edited records.Item) error {
	if slices.Equal(edited.DependsOn, held.DependsOn) {
		return nil
	}
	var given named
	for _, number := range edited.DependsOn {
		given.items = append(given.items, strconv.Itoa(number))
	}
	return w.refuseOldNumbers(label, given)
}

func refuseContent(project records.Project, held records.Item, current, content []byte) error {
	body, err := project.Body(held.Path, content)
	if problem, isProblem := errors.AsType[records.Problem](err); isProblem {
		return NotAccepted{problem}
	}
	closed := refuseIfClosed(held)
	currentBody, err := project.Body(held.Path, current)
	if err != nil {
		return err
	}
	if closed != nil && strings.TrimSuffix(string(content), body) != strings.TrimSuffix(string(current), currentBody) {
		return onlyItsProse(closed)
	}
	if refused := changesOfXP(writtenByXP, held.Path, held.Number, current, content); len(refused) > 0 {
		return refused
	}
	if problems := project.ProblemsWith(held.Path, content); len(problems) > 0 {
		return NotAccepted(problems)
	}
	if closed != nil && !reflect.DeepEqual(project.ItemWith(held, content), held) {
		return onlyItsProse(closed)
	}
	return nil
}

func onlyItsProse(closed error) error {
	return NotAccepted{{Text: closed.Error() + "; its text may still change outside its sections: put what you add under a heading of its own, such as ## Notes"}}
}

// What writes each field that no person writes; the other two dates come with any change.
var writtenByXP = map[string]string{
	"status":                 "xp status %d <status>",
	"started_at":             "xp status %d in_progress",
	"started_on":             "xp status %d in_progress",
	"started_by":             "xp status --by <name> %d in_progress",
	"agent":                  "xp status --agent <name> %d in_progress",
	"worktree":               "xp status --worktree <name> %d in_progress",
	"branch":                 "xp status --branch <name> %d in_progress",
	blockedAtField:           "xp edit --blocked <reason> %d",
	"closed_at":              "xp status %d done",
	"discard_reason":         "xp status --reason <reason> %d discarded",
	"deleted_at":             "xp delete %d",
	"status_before_deletion": "xp delete %d",
	"created_at":             "",
	"updated_at":             "",
}

func changesOfXP(commands map[string]string, file string, number int, current, content []byte) NotAccepted {
	var refused NotAccepted
	for _, change := range records.FieldsChanged(file, current, content) {
		command, ofXP := commands[change.Name]
		// Who takes a block away takes its date with it.
		if !ofXP || change.Name == blockedAtField && change.Line == 0 {
			continue
		}
		text := fmt.Sprintf("the field %q is written by xp alone; ", change.Name)
		if change.Before == "" {
			text += "take it out"
		} else {
			text += fmt.Sprintf("put back %q", change.Before)
		}
		if command != "" {
			text += fmt.Sprintf(`; "`+command+`" changes it`, number)
		}
		refused = append(refused, records.Problem{Line: change.Line, Text: text})
	}
	return refused
}

func whatChanged(project records.Project, file string, current, content []byte) string {
	return cmp.Or(strings.Join(partsChanged(project, file, current, content), ", "), "comments")
}

// The sections of the item are part of the text, as they are for who changes it alone.
func partsChanged(project records.Project, file string, current, content []byte) []string {
	var names []string
	for _, change := range records.FieldsChanged(file, current, content) {
		names = append(names, strings.ReplaceAll(change.Name, "_", " "))
	}
	slices.Sort(names)
	before, _ := project.Body(file, current)
	if after, _ := project.Body(file, content); after != before {
		names = append(names, "text")
	}
	return names
}
