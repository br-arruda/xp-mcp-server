package main

import (
	"errors"
	"flag"
	"io"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func checkRecords(args []string, stdout io.Writer) error {
	if len(args) > 0 && args[0] == decisionsType {
		return checkDecisions(args[1:], stdout)
	}
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	project := projectFlag(flags)
	output := outputFlag(flags)
	err := parse(flags, args)
	var asked help
	if errors.As(err, &asked) {
		asked.note = `The form of the decisions of the project is checked with "xp check decisions <file>...".`
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	check, err := workspace.Check(*project)
	if err != nil {
		return err
	}
	if err := writeRecord(stdout, *output, check, inMarkdown(stdout, func(w io.Writer) error { return writeCheck(w, check) })); err != nil {
		return err
	}
	if len(check.Problems) > 0 {
		return errToCorrect
	}
	return nil
}

// errToCorrect makes the command fail with nothing more to print: what is to correct is its answer.
var errToCorrect = errors.New("there is something to correct")

func writeCheck(w io.Writer, check core.Check) error {
	out := printer{w: w}
	if len(check.Problems) == 0 {
		out.printf("There is nothing to correct in the records of project %s.\n", inline(check.Project))
	} else {
		out.printf("# Project %s\n", inline(check.Project))
		writeProblems(&out, check.Problems)
	}
	writeProposals(&out, check.Proposals, check.IsUnjudged)
	return out.err
}

func writeProposals(out *printer, proposals []string, isUnjudged bool) {
	if isUnjudged {
		out.printf("\nThe priorities and the dependencies are judged once the files above are right.\n")
	}
	out.list("**To think about:**", inEachLine(proposals))
}
