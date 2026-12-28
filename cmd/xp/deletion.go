package main

import (
	"flag"
	"io"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func deleteItem(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("delete", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	itemType, positional, err := parseItem(flags, args, numberArgument)
	if err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	item, err := workspace.DeleteItem(core.ItemName{Project: *project, Number: positional[0], Type: itemType})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, printf(stdout, "%s %d of %s is now deleted; it was %s.\n",
		capitalized(item.Type), item.Number, records.PlaceInWords(item.Iteration), item.StatusBeforeDeletion))
}

func recoverItem(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("recover", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	itemType, positional, err := parseItem(flags, args, numberArgument, "<status>")
	if err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	item, err := workspace.RecoverItem(core.ItemRecovery{Project: *project, Number: positional[0], Type: itemType, Status: positional[1]})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, printf(stdout, "%s %d of %s is back, %s.\n",
		capitalized(item.Type), item.Number, records.PlaceInWords(item.Iteration), item.Status))
}
