package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func checkRecords(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	project := projectFlag(flags)
	output := outputFlag(flags)
	if err := parse(flags, args); err != nil {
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
	if err := writeRecord(stdout, *output, check, func() error { return writeCheck(stdout, check) }); err != nil {
		return err
	}
	if len(check.Problems) > 0 {
		return errToCorrect
	}
	return nil
}

// errToCorrect makes the command fail with nothing more to print: what is to correct is its answer.
var errToCorrect = errors.New("the records have something to correct")

func writeCheck(w io.Writer, check core.Check) error {
	out := printer{w: w}
	if len(check.Problems) == 0 {
		out.printf("There is nothing to correct in the records of project %s.\n", check.Project)
	} else {
		out.printf("Project %s\n", check.Project)
		writeProblems(&out, check.Problems)
	}
	writeProposals(&out, check.Proposals, check.IsUnjudged)
	return out.err
}

func writeProposals(out *printer, proposals []string, isUnjudged bool) {
	if isUnjudged {
		out.printf("\nThe priorities and the dependencies are judged once the files above are right.\n")
	}
	if len(proposals) > 0 {
		out.printf("\nTo think about:\n  %s\n", strings.Join(proposals, "\n  "))
	}
}
