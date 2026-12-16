package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"go.yaml.in/yaml/v4"
)

func editItem(args []string, stdout io.Writer) error {
	if rest, named := withoutType(args, textType, func(flags *flag.FlagSet) { editTextFlags(flags) }); named {
		return editText(rest, stdout)
	}
	if rest, named := withoutType(args, settingsType, func(flags *flag.FlagSet) { editSettingsFlags(flags) }); named {
		return editSettings(rest, stdout)
	}
	flags := flag.NewFlagSet("edit", flag.ContinueOnError)
	project, output, fields := editFlags(flags)
	itemType, positional, err := parseItem(flags, args, numberArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Without field flags it opens $EDITOR on the title, the fields and the sections as YAML. " + draftNote + " " +
			`The text of a story, a spike or an iteration is edited with "xp edit text [story|spike|iteration] <number>", ` +
			`where an artifact of the project lives with "xp edit settings --storage <repository|local> --path <path> <artifact>", ` +
			`the language of the records with "xp edit settings --mode <repository|user|fixed> [--language <name>] language", ` +
			`the heading of a section with "xp edit settings --heading <text> <section>", ` +
			`and the programs that xp calls on this host are confirmed with "xp edit settings --program <name>=<path>".`
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openToChange()
	if err != nil {
		return err
	}
	read, err := workspace.ReadItem(core.ItemName{Project: *project, Number: positional[0], Type: itemType})
	if err != nil {
		return err
	}
	change := core.ItemChange{Project: *project, Number: positional[0], Fields: fields}
	if len(fields) == 0 {
		if err := read.RefuseIfClosed(); err != nil {
			return err
		}
		return editInEditor(workspace, read, change, *output, stdout)
	}
	item, err := changeItem(workspace, read, change)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, func() error { return writeItem(stdout, item) })
}

func editFlags(flags *flag.FlagSet) (project *string, output *outputFormat, fields map[string]any) {
	project, output, fields = projectFlag(flags), outputFlag(flags), map[string]any{}
	textFlag(flags, fields, "title", "title", "the new title")
	storyFlags(flags, fields)
	spikeFlags(flags, fields)
	commonFlags(flags, fields)
	return project, output, fields
}

func editInEditor(workspace core.Workspace, read core.Item, change core.ItemChange, output outputFormat, stdout io.Writer) error {
	opened, err := editableText(read)
	if err != nil {
		return err
	}
	named := fmt.Sprintf("%s %d", read.Type, read.Number)
	draft := func() (*os.File, error) { return workspace.NewDraft(read.Project, named, ".yaml") }
	return inEditor(opened, draft, named, "give the fields to change as flags", stdout, func(saved []byte) (func() error, error) {
		item, err := writeEdited(workspace, read, change, opened, saved)
		return func() error {
			return writeRecord(stdout, output, item, func() error { return writeItem(stdout, item) })
		}, err
	})
}

// The text the person saved is kept in its file whenever it is not written, so that it is never lost.
func inEditor(opened []byte, draft func() (*os.File, error), named, otherwise string, stdout io.Writer,
	write func(saved []byte) (printed func() error, err error)) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return errors.New("there is no editor to open; set EDITOR, or " + otherwise)
	}
	if err := settle("sh"); err != nil {
		return err
	}
	if err := program.Find("sh").Err(); err != nil {
		return fmt.Errorf("the editor cannot be opened: %w", err)
	}
	path, saved, err := openInEditor(editor, opened, draft, stdout)
	if path == "" {
		return err
	}
	if err != nil {
		return keptText(err, path)
	}
	if bytes.Equal(saved, opened) {
		if err := os.Remove(path); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "Nothing changed in %s; nothing was written.\n", named)
		return err
	}
	printed, err := write(saved)
	if err != nil {
		return keptText(err, path)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return printed()
}

func keptText(refusal error, path string) error {
	return fmt.Errorf("%v\nNothing was written; your text is kept in %s", refusal, path)
}

const draftNote = "What is in the editor is a file of .drafts, in the folder of the records, until it is written."

func openInEditor(editor string, text []byte, draft func() (*os.File, error), stdout io.Writer) (path string, saved []byte, err error) {
	file, err := draft()
	if err != nil {
		return "", nil, err
	}
	if _, err := file.Write(text); err != nil {
		return "", nil, errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return "", nil, err
	}
	run := program.Command(context.Background(), "sh", "-c", editor+` "$1"`, "sh", file.Name())
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, stdout, os.Stderr
	if err := run.Run(); err != nil {
		return file.Name(), nil, fmt.Errorf("the editor failed: %w", err)
	}
	saved, err = os.ReadFile(file.Name())
	return file.Name(), saved, err
}

func editableText(item core.Item) ([]byte, error) {
	type field struct {
		name  string
		value any
	}
	fields := []field{{"title", item.Title}, {"acceptance_criteria", item.AcceptanceCriteria}, {"points", item.Points}}
	if item.Type == "spike" {
		fields = []field{{"title", item.Title}, {"uncertainties", item.Uncertainties}, {"time_box", item.TimeBox}}
	}
	root := &yaml.Node{Kind: yaml.MappingNode}
	for _, field := range append(fields, field{"priority", item.Priority}, field{"depends_on", item.DependsOn}, field{"theme", item.Theme}, field{"origin", item.Origin}) {
		var value yaml.Node
		// An empty one is shown without a value, as a field to fill in.
		if !reflect.ValueOf(field.value).IsZero() {
			if err := value.Encode(field.value); err != nil {
				return nil, err
			}
			if value.Kind == yaml.SequenceNode {
				value.Style = yaml.FlowStyle
			}
		} else {
			value = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
		}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: field.name}, &value)
	}
	return yaml.Dump(root)
}

// Only what the person changed is sent, and a line taken out leaves its field as it is.
func writeEdited(workspace core.Workspace, read core.Item, change core.ItemChange, opened, saved []byte) (core.Item, error) {
	var before map[string]any
	if err := errors.Join(yaml.Load(opened, &before), yaml.Load(saved, &change.Fields)); err != nil {
		return core.Item{}, fmt.Errorf("the text is not valid YAML, with one value for each field: %w", err)
	}
	maps.DeleteFunc(change.Fields, func(field string, value any) bool {
		was, shown := before[field]
		return shown && reflect.DeepEqual(value, was)
	})
	if len(change.Fields) == 0 {
		return read, nil
	}
	return changeItem(workspace, read, change)
}

func changeItem(workspace core.Workspace, read core.Item, change core.ItemChange) (core.Item, error) {
	change.Version = read.Version
	item, err := workspace.ChangeItem(change)
	return item, shownIfStale(workspace, read, change.Project, err)
}

// The core refuses a stale version with the item as JSON; a person reads it as xp show prints it.
func shownIfStale(workspace core.Workspace, read core.Item, project string, err error) error {
	if _, taken := errors.AsType[core.AlreadyInProgress](err); err == nil || taken {
		return err
	}
	current, readErr := workspace.ReadItem(core.ItemName{Project: project, Number: strconv.Itoa(read.Number)})
	if readErr != nil || current.Version == read.Version {
		return err
	}
	var shown strings.Builder
	if err := writeItem(&shown, current); err != nil {
		return err
	}
	return fmt.Errorf("%s %d changed since it was read, and nothing was changed; this is the %s now:\n%s",
		current.Type, current.Number, current.Type, strings.TrimSuffix(shown.String(), "\n"))
}
