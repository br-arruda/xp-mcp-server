package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const documentType = "document"

func listDocuments(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list documents", flag.ContinueOnError)
	from, output := sourceFlags(flags), outputFlag(flags)
	if err := errors.Join(parse(flags, args), from.check()); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read := func(label string) (core.Documents, error) { return workspace.ReadDocuments(label, "") }
	if *from.every {
		every, err := readEvery(workspace, read)
		if err != nil {
			return err
		}
		return writeRecord(stdout, *output, every, inMarkdown(stdout, func(w io.Writer) error { return writeDocuments(w, "", every.Projects) }))
	}
	found, err := read(*from.project)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, found, inMarkdown(stdout, func(w io.Writer) error { return writeDocuments(w, found.Project, []core.Documents{found}) }))
}

// writeDocuments takes the folder and the branch from the first, because every project is read in the same checkout.
func writeDocuments(w io.Writer, label string, all []core.Documents) error {
	out := printer{w: w}
	out.printf("# %s\n\n", titleOfProject(label))
	out.field("Folder", all[0].Folder)
	out.field("Branch", all[0].Branch)
	var rows [][]string
	var projects, missing, problems []string
	for _, found := range all {
		for _, document := range found.Documents {
			rows, projects = append(rows, []string{document.Name, document.Title, document.Path}), append(projects, found.Project)
		}
		for _, one := range found.Missing {
			if label == "" {
				one = found.Project + ": " + one
			}
			missing = append(missing, one)
		}
		problems = append(problems, found.Problems...)
	}
	if len(rows) > 0 {
		out.table(withProjects(label, []string{"NAME", titleHeader, "PATH"}, rows, func(row int) string { return projects[row] }))
	}
	out.list("**Not read:**", inEachLine(missing))
	writeProblems(&out, problems)
	return out.err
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
