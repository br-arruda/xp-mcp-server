package main

import (
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func listCriteria(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list criteria", flag.ContinueOnError)
	var filter core.CriteriaFilter
	from := sourceFlags(flags)
	output := outputFlag(flags)
	flags.StringVar(&filter.Iteration, "iteration", "", "only the items of this iteration, or backlog; without it and a number, those of the open iterations")
	flags.StringVar(&filter.Status, "status", "", "only the items in this status: pending, in_progress, done, discarded or blocked; without it and a number, the open ones")
	flags.BoolVar(&filter.OfClient, "client", false, "only the criteria that start with (client), which wait for the person to validate them")
	optional := "[" + numberArgument + "]"
	if err := parseFlags(flags, args, []string{optional}); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return misuse{"takes at most one " + numberArgument + ", of a story or a bug"}
	}
	filter.Project, filter.Item = *from.project, flags.Arg(0)
	if err := errors.Join(from.check(), from.checkIteration(filter.Iteration)); err != nil {
		return err
	}
	if *from.every && filter.Item != "" {
		return invalidValue{"a number is of one project; give --project in place of -" + everyFlag}
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	if *from.every {
		every, err := readEvery(workspace, func(label string) (core.CriteriaLeft, error) {
			filter.Project = label
			return workspace.ReadCriteriaLeft(filter)
		})
		if err != nil {
			return err
		}
		return writeRecord(stdout, *output, every, inMarkdown(stdout, func(w io.Writer) error { return writeCriteriaLeft(w, criteriaOfEvery(every.Projects)) }))
	}
	left, err := workspace.ReadCriteriaLeft(filter)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, left, inMarkdown(stdout, func(w io.Writer) error { return writeCriteriaLeft(w, left) }))
}

// The place of a criterion is written out, because markdown counts by itself the items of a list with numbers.
func writeCriteriaLeft(w io.Writer, left core.CriteriaLeft) error {
	out := printer{w: w}
	out.printf("# %s\n", titleOfProject(left.Project))
	if len(left.Items) == 0 {
		out.printf("\nNo acceptance criterion chosen is left to meet.\n")
	}
	for _, item := range left.Items {
		place := capitalized(records.PlaceInWords(item.Iteration))
		if item.Project != "" {
			place = titleOfProject(item.Project) + ", " + records.PlaceInWords(item.Iteration)
		}
		out.printf("\n## %s %d: %s\n\n%s, %s, %s priority; %d of %d met", capitalized(item.Type), item.Number, inline(core.TitleInWords(item.Title, item.NeedsRefinement)), place,
			inline(stateWithReason(item.State, item.Blocked, item.BlockedAt)), item.Priority, item.Met, item.Total)
		switch item.WaitingItems {
		case 0:
		case 1:
			out.printf("; 1 item waits for it")
		default:
			out.printf("; %d items wait for it", item.WaitingItems)
		}
		out.printf("\n\n")
		for _, c := range item.NotMet {
			client := ""
			switch {
			case c.ValidatedOn != "":
				client = "(client, " + c.ValidatedOn + ") "
			case c.IsOfClient:
				client = "(client) "
			}
			out.printf("- **%d.** %s%s\n", c.Place, client, strings.ReplaceAll(c.Text, "\n", "\n  "))
		}
	}
	writeProblems(&out, left.Problems)
	return out.err
}

// validationsLine names the command that lists them, so that neither the person nor an assistant misses them.
func validationsLine(count int, flag string) string {
	switch count {
	case 0:
		return ""
	case 1:
		return "\n1 validation waits for you: `xp list criteria --client" + flag + "`\n"
	}
	return "\n" + strconv.Itoa(count) + " validations wait for you: `xp list criteria --client" + flag + "`\n"
}
