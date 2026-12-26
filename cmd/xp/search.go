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
	project := projectFlag(flags)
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
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	items, err := workspace.SearchItems(strings.Join(flags.Args(), " "), core.ItemFilter{Project: *project, Type: string(only), Status: *status, Tags: tags})
	if err != nil {
		return err
	}
	noun := strings.ReplaceAll(*status, "_", " ") + " story, spike or bug with all these words"
	return writeList(stdout, *output, items, sheetOfFoundItems(items.Items), items.Problems, inMarkdown(stdout, func(w io.Writer) error {
		return writeItems(w, items, strings.TrimPrefix(noun, "all "))
	}))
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
