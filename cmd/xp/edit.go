package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func editItem(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit", flag.ContinueOnError)
	project := flags.String("project", "", "label of the project")
	title := flags.String("title", "", "the new title")
	document := map[string]any{}
	storyFlags(flags, document)
	spikeFlags(flags, document)
	err := parse(flags, args, "<label>")
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Without field flags it opens $EDITOR on the title and the document as JSON, which the standard " +
			"library reads and writes exactly; a terminal interface for comfortable editing is later work."
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read, err := workspace.ReadItem(core.ItemLabels{Project: *project, Label: flags.Arg(0)})
	if err != nil {
		return err
	}
	change := core.ItemChange{Project: *project, Label: flags.Arg(0), Title: *title, Document: document}
	if *title == "" && len(document) == 0 {
		return editInEditor(workspace, read, change, stdout)
	}
	item, err := changeItem(workspace, read, change)
	if err != nil {
		return err
	}
	return writeItem(stdout, item)
}

type editable struct {
	Title    string         `json:"title"`
	Document map[string]any `json:"document"`
}

func editInEditor(workspace core.Workspace, read core.Item, change core.ItemChange, stdout io.Writer) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return errors.New("there is no editor to open; set EDITOR, or give the fields to change as flags")
	}
	opened, err := json.MarshalIndent(editable{Title: read.Title, Document: read.Document}, "", "  ")
	if err != nil {
		return err
	}
	opened = append(opened, '\n')
	file, err := os.CreateTemp("", "xp-edit-*.json")
	if err != nil {
		return err
	}
	path := file.Name()
	if _, err := file.Write(opened); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return err
	}
	run := exec.Command("sh", "-c", editor+` "$1"`, "sh", path)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, stdout, os.Stderr
	if err := run.Run(); err != nil {
		return err
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if bytes.Equal(saved, opened) {
		if err := os.Remove(path); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "Nothing changed in %s %q; nothing was written.\n", read.Type, read.Label)
		return err
	}
	var edited editable
	if err := json.Unmarshal(saved, &edited); err != nil {
		return err
	}
	change.Title, change.Document = edited.Title, edited.Document
	item, err := changeItem(workspace, read, change)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return writeItem(stdout, item)
}

// The core refuses a stale version with the item as JSON; a person reads it as xp show prints it.
func changeItem(workspace core.Workspace, read core.Item, change core.ItemChange) (core.Item, error) {
	change.Version = read.Version
	item, err := workspace.ChangeItem(change)
	if err == nil {
		return item, nil
	}
	current, readErr := workspace.ReadItem(core.ItemLabels{Project: change.Project, Label: change.Label})
	if readErr != nil || current.Version == read.Version {
		return core.Item{}, err
	}
	var shown strings.Builder
	if err := writeItem(&shown, current); err != nil {
		return core.Item{}, err
	}
	return core.Item{}, fmt.Errorf("%s %q changed since it was read, and nothing was changed; this is the %s now:\n%s",
		current.Type, current.Label, current.Type, strings.TrimSuffix(shown.String(), "\n"))
}
