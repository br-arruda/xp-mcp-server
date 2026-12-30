package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func search(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("search", flag.ContinueOnError)
	from := sourceFlags(flags)
	output := outputFlagOfAList(flags)
	status := flags.String("status", "open", "only the ones in this status: open, all, pending, in_progress, blocked, done or discarded")
	var only typeFilter
	flags.Var(&only, "type", "only the ones of this `type`: story, spike or bug, or its letter, S, K or B")
	var tags tagFilter
	tagFlag(flags, &tags)
	arguments := []string{"<words>"}
	if err := parseFlags(flags, args, arguments); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return checkCount(nil, arguments)
	}
	for _, word := range flags.Args() {
		if strings.HasPrefix(word, "-") {
			return invalidValue{fmt.Sprintf("%q comes after a word; give the flags first, and a word without the hyphens it starts with", word)}
		}
	}
	if err := from.check(); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read := func(label string) (core.Items, error) {
		return workspace.SearchItems(strings.Join(flags.Args(), " "), core.ItemFilter{Project: label, Type: string(only), Status: *status, Tags: tags})
	}
	noun := strings.TrimPrefix(strings.ReplaceAll(*status, "_", " ")+" story, spike or bug with all these words", "all ")
	return from.writeItems(stdout, *output, workspace, read, nil, sheetOfFoundItems, func(w io.Writer, items core.Items) error { return writeItems(w, items, noun) })
}

func sheetOfFoundItems(items []core.ListedItem) sheet {
	made := sheetOfItems(items)
	made.columns = append(made.columns, "line")
	for n, item := range items {
		made.rows[n] = append(made.rows[n], item.Line)
	}
	return made
}

// withLinesIfAny has the column of the lines right after the title only in the table of a search.
func withLinesIfAny(items []core.ListedItem, headers []string, rows [][]string) ([]string, [][]string) {
	after := slices.Index(headers, titleHeader) + 1
	if !slices.ContainsFunc(items, func(item core.ListedItem) bool { return item.Line != "" }) {
		return headers, rows
	}
	for n, item := range items {
		rows[n] = slices.Insert(rows[n], after, item.Line)
	}
	return slices.Insert(headers, after, lineHeader), rows
}
