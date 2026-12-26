package main

import (
	"flag"
	"io"
	"strings"
)

const documentType = "document"

func listDocuments(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list documents", flag.ContinueOnError)
	project, output := settingsFlags(flags)
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	found, err := workspace.ReadDocuments(*project, "")
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, found, inMarkdown(stdout, func(w io.Writer) error {
		out := printer{w: w}
		out.printf("# Project %s\n\n", inline(found.Project))
		out.field("Folder", found.Folder)
		out.field("Branch", found.Branch)
		var rows [][]string
		for _, document := range found.Documents {
			rows = append(rows, []string{document.Name, document.Title, document.Path})
		}
		if len(rows) > 0 {
			out.table([]string{"NAME", titleHeader, "PATH"}, rows)
		}
		out.list("**Not read:**", inEachLine(found.Missing))
		writeProblems(&out, found.Problems)
		return out.err
	}))
}

func showDocument(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("show document", flag.ContinueOnError)
	project, output := settingsFlags(flags)
	if err := parse(flags, args, "<name>"); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	found, err := workspace.ReadDocuments(*project, flags.Arg(0))
	if err != nil {
		return err
	}
	toCorrect = found.Problems
	return writeRecord(stdout, *output, found, inMarkdown(stdout, func(w io.Writer) error {
		out := printer{w: w}
		for _, document := range found.Documents {
			out.printf("%s\n", strings.TrimSuffix(document.Text, "\n"))
		}
		return out.err
	}))
}
