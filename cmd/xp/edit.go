package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"go.yaml.in/yaml/v4"
)

func editItem(args []string, stdout io.Writer) error {
	if rest, named := withoutType(args, textType, 1, func(flags *flag.FlagSet) { editTextFlags(flags) }); named {
		return editText(rest, stdout)
	}
	if rest, named := namesSettings(args, func(flags *flag.FlagSet) { editSettingsFlags(flags) }, func(flags *flag.FlagSet) { editFlags(flags) }); named {
		return editSettings(rest, stdout)
	}
	flags := flag.NewFlagSet("edit", flag.ContinueOnError)
	project, title, output, document := editFlags(flags)
	itemType, positional, err := parseItem(flags, args, labelArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Without field flags it opens $EDITOR on the title and the document as YAML. " +
			`The text of a story, a spike or an iteration is edited with "xp edit text [story|spike|iteration] <label>", ` +
			`where an artifact of the project lives with "xp edit settings --storage <repository|local> --path <path> <artifact>", ` +
			`and the language of the records with "xp edit settings --mode <repository|user|fixed> [--language <name>] language".`
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read, err := workspace.ReadItem(core.ItemLabels{Project: *project, Label: positional[0], Type: itemType})
	if err != nil {
		return err
	}
	change := core.ItemChange{Project: *project, Label: positional[0], Title: *title, Document: document}
	if *title == "" && len(document) == 0 {
		if err := read.RefuseIfClosed(); err != nil {
			return err
		}
		return editInEditor(workspace, read, change, *output, stdout)
	}
	item, err := changeItem(workspace, read, change)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, func() error { return writeItem(stdout, workspace, *project, item) })
}

func editFlags(flags *flag.FlagSet) (project, title *string, output *outputFormat, document map[string]any) {
	project, title, output, document = projectFlag(flags), flags.String("title", "", "the new title"), outputFlag(flags), map[string]any{}
	storyFlags(flags, document)
	spikeFlags(flags, document)
	return project, title, output, document
}

type editable struct {
	Title    string         `json:"title"`
	Document map[string]any `json:"document"`
}

func editInEditor(workspace core.Workspace, read core.Item, change core.ItemChange, output outputFormat, stdout io.Writer) error {
	opened, err := editableText(read)
	if err != nil {
		return err
	}
	named := fmt.Sprintf("%s %q", read.Type, read.Label)
	return inEditor(opened, "xp-edit-*.yaml", named, "give the fields to change as flags", stdout, func(saved []byte) (func() error, error) {
		item, err := writeEdited(workspace, read, change, saved)
		return func() error {
			return writeRecord(stdout, output, item, func() error { return writeItem(stdout, workspace, change.Project, item) })
		}, err
	})
}

// The text the person saved is kept in its file whenever it is not written, so that it is never lost.
func inEditor(opened []byte, pattern, named, otherwise string, stdout io.Writer,
	write func(saved []byte) (printed func() error, err error)) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return errors.New("there is no editor to open; set EDITOR, or " + otherwise)
	}
	path, saved, err := openInEditor(editor, opened, pattern, stdout)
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

func openInEditor(editor string, text []byte, pattern string, stdout io.Writer) (path string, saved []byte, err error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", nil, err
	}
	if _, err := file.Write(text); err != nil {
		return "", nil, errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return "", nil, err
	}
	run := exec.Command("sh", "-c", editor+` "$1"`, "sh", file.Name())
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, stdout, os.Stderr
	if err := run.Run(); err != nil {
		return file.Name(), nil, fmt.Errorf("the editor failed: %w", err)
	}
	saved, err = os.ReadFile(file.Name())
	return file.Name(), saved, err
}

var editedFirst = []string{"acceptance_criteria", "uncertainties", "points", "time_box"}

func editableText(item core.Item) ([]byte, error) {
	document := &yaml.Node{Kind: yaml.MappingNode}
	fields := slices.Sorted(maps.Keys(item.Document))
	slices.SortStableFunc(fields, func(a, b string) int {
		return cmp.Compare(firstness(a), firstness(b))
	})
	for _, field := range fields {
		if err := addEntry(document, field, item.Document[field]); err != nil {
			return nil, err
		}
	}
	root := &yaml.Node{Kind: yaml.MappingNode}
	if err := addEntry(root, "title", item.Title); err != nil {
		return nil, err
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "document"}, document)
	return yaml.Dump(root)
}

func firstness(field string) int {
	if index := slices.Index(editedFirst, field); index >= 0 {
		return index
	}
	return len(editedFirst)
}

func addEntry(mapping *yaml.Node, key string, value any) error {
	var encoded yaml.Node
	if err := encoded.Encode(value); err != nil {
		return err
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &encoded)
	return nil
}

// Passing the loaded text through JSON gives the document the types the core validates, the same
// as a tool call: a number as float64 rather than the int YAML loads.
func writeEdited(workspace core.Workspace, read core.Item, change core.ItemChange, saved []byte) (core.Item, error) {
	var loaded any
	if err := yaml.Load(saved, &loaded); err != nil {
		return core.Item{}, fmt.Errorf("the text is not valid YAML: %w", err)
	}
	asJSON, err := json.Marshal(loaded)
	if err != nil {
		return core.Item{}, err
	}
	var edited editable
	if err := json.Unmarshal(asJSON, &edited); err != nil {
		return core.Item{}, err
	}
	change.Title, change.Document = edited.Title, edited.Document
	return changeItem(workspace, read, change)
}

func changeItem(workspace core.Workspace, read core.Item, change core.ItemChange) (core.Item, error) {
	change.Version = read.Version
	item, err := workspace.ChangeItem(change)
	return item, shownIfStale(workspace, read, change.Project, err)
}

// The core refuses a stale version with the item as JSON; a person reads it as xp show prints it.
func shownIfStale(workspace core.Workspace, read core.Item, project string, err error) error {
	if err == nil {
		return nil
	}
	current, readErr := workspace.ReadItem(core.ItemLabels{Project: project, Label: read.Label})
	if readErr != nil || current.Version == read.Version {
		return err
	}
	var shown strings.Builder
	if err := writeItem(&shown, workspace, project, current); err != nil {
		return err
	}
	return fmt.Errorf("%s %q changed since it was read, and nothing was changed; this is the %s now:\n%s",
		current.Type, current.Label, current.Type, strings.TrimSuffix(shown.String(), "\n"))
}
