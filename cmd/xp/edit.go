package main

import (
	"flag"
	"fmt"
	"io"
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
	if err := parse(flags, args, "<label>"); err != nil {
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
	item, err := changeItem(workspace, read, core.ItemChange{
		Project: *project, Label: flags.Arg(0), Title: *title, Document: document,
	})
	if err != nil {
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
