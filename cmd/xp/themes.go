package main

import (
	"flag"
	"io"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func themesFlags(flags *flag.FlagSet) (project *string, toTags *bool) {
	return flags.String("project", "", "label of the project; without it, every project of this repository"),
		flags.Bool("to-tags", false, "write the tags in place of the themes, in one commit for each project; without it, only say what would change")
}

func editThemes(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit themes", flag.ContinueOnError)
	project, toTags := themesFlags(flags)
	if err := parse(flags, args); err != nil {
		return err
	}
	open := openWorkspace
	if *toTags {
		open = openToChange
	}
	workspace, err := open()
	if err != nil {
		return err
	}
	all, err := workspace.ReadThemes(*project)
	if err != nil {
		return err
	}
	for _, themes := range all {
		// Also with no theme left, for a conversion that was interrupted left its files to commit.
		if *toTags {
			if themes, err = workspace.ConvertThemes(themes.Project); err != nil {
				return err
			}
		}
		if err := inMarkdown(stdout, func(w io.Writer) error { return writeThemes(w, themes, *toTags) })(); err != nil {
			return err
		}
	}
	return nil
}

func writeThemes(w io.Writer, themes core.Themes, areTags bool) error {
	out := printer{w: w}
	out.printf("# Project %s\n", inline(themes.Project))
	var rows [][]string
	for _, theme := range themes.Themes {
		rows = append(rows, []string{theme.Name, theme.Tag, numbers(theme.Items)})
	}
	switch {
	case len(rows) == 0:
		out.printf("\nNo item has a theme that can become a tag.\n")
	case areTags:
		out.printf("\nThese themes are now tags of their items.\n")
	default:
		out.printf("\nEach theme becomes a tag of its items with `xp edit themes --to-tags`; nothing was changed. "+
			"The records are then of model %d, which an earlier xp, on another machine, only reads.\n", records.ModelWithoutThemes)
	}
	if len(rows) > 0 {
		out.table([]string{"THEME", "TAG", "ITEMS"}, rows)
	}
	writeProblems(&out, themes.Problems)
	return out.err
}
