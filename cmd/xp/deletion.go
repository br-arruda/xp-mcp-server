package main

import (
	"flag"
	"io"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func deleteItem(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("delete", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	itemType, positional, err := parseItem(flags, args, labelArgument)
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	item, err := workspace.DeleteItem(core.ItemLabels{Project: *project, Label: positional[0], Type: itemType})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, printf(stdout, "%s %q of iteration %q is now deleted; it was %s.\n",
		capitalized(item.Type), item.Label, item.Iteration, item.StatusBeforeDeletion))
}

func recoverItem(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("recover", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	itemType, positional, err := parseItem(flags, args, labelArgument, "<status>")
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	item, err := workspace.RecoverItem(core.ItemRecovery{Project: *project, Label: positional[0], Type: itemType, Status: positional[1]})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, printf(stdout, "%s %q of iteration %q is back, %s.\n",
		capitalized(item.Type), item.Label, item.Iteration, item.Status))
}
