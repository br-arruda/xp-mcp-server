package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// Text is all that is below the fields in the file of a record.
type Text struct {
	Project string `json:"project"`
	Type    string `json:"type"`
	Number  int    `json:"number"`
	Path    string `json:"path"`
	Text    string `json:"text"`
	Version string `json:"version"`
}

// The type is that of the record whose text is read: an iteration, or else a story, a spike or a bug,
// whose number alone names it in the whole project.
func (w Workspace) ReadText(name ItemName) (text Text, err error) {
	err = w.read(name.Project, func(project records.Project, tree fs.FS) error {
		record, err := findTextRecord(project, name)
		if err != nil {
			return err
		}
		content, err := fs.ReadFile(tree, record.path)
		if err != nil {
			return err
		}
		text, err = w.textOf(project, record, content)
		return err
	})
	return text, err
}

type textRecord struct {
	recordType string
	number     int
	path       string
	item       records.Item
}

func findTextRecord(project records.Project, name ItemName) (textRecord, error) {
	if name.Type != iterationType {
		item, err := findItem(project, name)
		return textRecord{recordType: item.Type, number: item.Number, path: item.Path, item: item}, err
	}
	number, err := parseIterationNumber(name.Number)
	if err != nil {
		return textRecord{}, err
	}
	iteration, err := findIteration(project, number)
	return textRecord{recordType: iterationType, number: iteration.Number, path: iteration.Path}, err
}

func (w Workspace) textOf(project records.Project, record textRecord, content []byte) (Text, error) {
	body, err := project.Body(record.path, content)
	if err != nil {
		return Text{}, err
	}
	return Text{
		Project: project.Label, Type: record.recordType, Number: record.number, Path: w.pathOf(record.path),
		Text: body, Version: versionOf([]byte(body)),
	}, nil
}

type TextChange struct {
	Project string
	Number  string
	Type    string
	Text    string
	Version string
	Append  bool
	// The person wrote it in an editor, so what they ticked was validated by them.
	ByHand bool
}

func (c TextChange) named() named {
	if c.Type == iterationType {
		return named{iterations: []string{c.Number}}
	}
	return named{items: []string{c.Number}}
}

func (w Workspace) ChangeText(change TextChange) (text Text, err error) {
	if change.Append && change.Version != "" {
		return Text{}, errors.New("give either the version of the text that was read, to replace it, or append, to add to its end, not both")
	}
	if !change.Append && change.Version == "" {
		return Text{}, errors.New("give the version of the text that was read, to replace it, or append, to add to its end")
	}
	var record textRecord
	err = w.write(change.Project, change.named(), func(d *draft) error {
		record, err = findTextRecord(d.project, ItemName{Number: change.Number, Type: change.Type})
		if err != nil {
			return err
		}
		content, err := fs.ReadFile(d.tree, record.path)
		if err != nil {
			return err
		}
		if err := d.refuseBroken(record.path); err != nil {
			return err
		}
		current, err := w.textOf(d.project, record, content)
		if err != nil {
			return err
		}
		body := change.Text
		if change.Append {
			body = added(current.Text, change.Text)
		} else if change.Version != current.Version {
			return StaleText{Current: current, Read: change.Version}
		}
		d.says(record.path, "text changed")
		if err := d.edit(record.path, records.SetBody(body)); err != nil {
			return err
		}
		if record.recordType == iterationType {
			return nil
		}
		return d.finishText(record.item, change)
	}, func(project records.Project, now newNumbers) error {
		text, err = w.writtenText(project, change.Type, now.of(record.number, change.Type == iterationType))
		return err
	})
	if err != nil {
		return Text{}, err
	}
	return text, nil
}

func (d *draft) finishText(held records.Item, change TextChange) error {
	file := &d.change.Files[0]
	written := d.project.ItemWith(held, file.Content)
	if reflect.DeepEqual(written, held) {
		return nil
	}
	if err := refuseIfClosed(held); err != nil {
		return onlyItsProse(err)
	}
	if change.Append {
		return fmt.Errorf("the text added would change a section of %s %d, so nothing was written: start it with a heading of its own, "+
			"such as ## Notes, or change the section with its version", held.Type, held.Number)
	}
	if !change.ByHand {
		if err := refuseNotSaid(held.AcceptanceCriteria, written.AcceptanceCriteria); err != nil {
			return err
		}
	}
	var err error
	file.Content, err = d.project.Change(file.Path, file.Content, editsOfCriteria(held, written)...)
	return err
}

// What may go on in the next line: a list, one with numbers, a table.
var goesOn = []*regexp.Regexp{regexp.MustCompile(`^\s*[-*+] `), regexp.MustCompile(`^\s*\d+[.)] `), regexp.MustCompile(`^\s*\|`)}

// added puts one empty line between the two, without which markdown may take one for a part of the other; a list or
// a table that goes on has none.
func added(text, more string) string {
	before, after := strings.TrimRight(text, "\r\n"), strings.TrimLeft(more, "\r\n")
	if before == "" || after == "" {
		return text + more
	}
	last := before[strings.LastIndex(before, "\n")+1:]
	continues := func(kind *regexp.Regexp) bool { return kind.MatchString(last) && kind.MatchString(after) }
	if after == more && slices.ContainsFunc(goesOn, continues) {
		return before + "\n" + after
	}
	return before + "\n\n" + after
}

// What is in the file is what the hooks left there, and may be joined with what another host wrote.
func (w Workspace) writtenText(project records.Project, recordType string, number int) (Text, error) {
	record, err := findTextRecord(project, ItemName{Number: strconv.Itoa(number), Type: recordType})
	if err != nil {
		return Text{}, err
	}
	content, err := os.ReadFile(w.pathOf(record.path))
	if err != nil {
		return Text{}, err
	}
	return w.textOf(project, record, content)
}

// StaleText keeps the current text apart, because a person at the command line is told where it is
// rather than shown it as JSON, as the refusal does for an assistant.
type StaleText struct {
	Current Text
	Read    string
}

func (e StaleText) Changed() string {
	return fmt.Sprintf("the text of %s %d changed since version %s was read, and nothing was written",
		e.Current.Type, e.Current.Number, e.Read)
}

func (e StaleText) Error() string {
	answer, err := json.Marshal(e.Current)
	if err != nil {
		return err.Error()
	}
	return e.Changed() + "; merge your text into the text as it is now, below, and try again with its version:\n" + string(answer)
}
