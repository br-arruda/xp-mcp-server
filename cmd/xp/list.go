package main

import (
	"errors"
	"flag"
	"io"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

var listings = map[string]subcommand{
	"projects":   listProjects,
	"iterations": listIterations,
	"items":      itemList("items", "", "story, spike or bug"),
	"stories":    itemList("stories", "story", "story"),
	"spikes":     itemList("spikes", "spike", "spike"),
	"bugs":       itemList("bugs", "bug", "bug"),
	"criteria":   listCriteria,
}

var list = byType(listings, "projects, iterations, items, stories, spikes, bugs or criteria")

func listProjects(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list projects", flag.ContinueOnError)
	output := outputFlag(flags)
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	projects, err := workspace.ReadProjects()
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, projects, func() error { return writeProjects(stdout, projects) })
}

func writeProjects(w io.Writer, projects core.Projects) error {
	var problems []string
	return writeTable(w, func(out *printer) {
		if len(projects.Projects) == 0 {
			out.printf("There is no project in this repository.\n")
		} else {
			out.printf("LABEL\n")
		}
		for _, project := range projects.Projects {
			out.printf("%s\n", project.Label)
			problems = append(problems, project.Problems...)
		}
		writeProblems(out, problems)
	})
}

func listIterations(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list iterations", flag.ContinueOnError)
	project := projectFlag(flags)
	output := outputFlag(flags)
	var filter core.IterationFilter
	flags.StringVar(&filter.Status, "status", "", "only the iterations in this status: open or closed")
	daysFlags(flags, &filter.Created, &filter.Closed, "closed")
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	filter.Project = *project
	iterations, err := workspace.ReadIterations(filter)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, iterations, func() error { return writeIterations(stdout, iterations, filter) })
}

func writeIterations(w io.Writer, iterations core.Iterations, filter core.IterationFilter) error {
	return writeTable(w, func(out *printer) {
		out.printf("Project %s\n\n", iterations.Project)
		if len(iterations.Iterations) == 0 {
			status, ofThoseDays := filter.Status, ""
			if status != "" {
				status += " "
			}
			if filter.Created != (core.Days{}) || filter.Closed != (core.Days{}) {
				ofThoseDays = " of those days"
			}
			out.printf("There is no %siteration%s in this project.\n", status, ofThoseDays)
		} else {
			out.printf("NUMBER\tSTATUS\tENDING\tCLOSED\tIN PROGRESS\tREADY\tBLOCKED\tWAITING\tDONE\tDISCARDED\tTITLE\n")
		}
		for _, iteration := range iterations.Iterations {
			out.printf("%d\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n", iteration.Number, iteration.Status,
				orDash(iteration.Ending), orDash(core.LocalTime(iteration.ClosedAt)), iteration.StartedItems, iteration.ReadyItems, iteration.BlockedItems, iteration.WaitingItems,
				iteration.DoneItems, iteration.DiscardedItems, iteration.Title)
		}
		writeProblems(out, iterations.Problems)
	})
}

func daysFlags(flags *flag.FlagSet, created, closed *core.Days, closedInWords string) {
	dayFlag(flags, &created.Since, "created-since", "only the ones created on this `day`, as 2026-12-17, or after it")
	dayFlag(flags, &created.Until, "created-until", "only the ones created on this `day` or before it")
	dayFlag(flags, &closed.Since, "closed-since", "only the ones "+closedInWords+" on this `day` or after it")
	dayFlag(flags, &closed.Until, "closed-until", "only the ones "+closedInWords+" on this `day` or before it")
}

func dayFlag(flags *flag.FlagSet, day *string, name, usage string) {
	flags.Func(name, usage, func(given string) error {
		if _, err := time.Parse(time.DateOnly, given); err != nil {
			return errors.New("give a day as 2026-12-17")
		}
		*day = given
		return nil
	})
}

func orDash(text string) string {
	if text == "" {
		return "-"
	}
	return text
}

func itemList(plural, itemType, noun string) subcommand {
	return func(args []string, stdout io.Writer) error {
		flags := flag.NewFlagSet("list "+plural, flag.ContinueOnError)
		filter := core.ItemFilter{Type: itemType}
		project := projectFlag(flags)
		output := outputFlag(flags)
		flags.StringVar(&filter.Iteration, "iteration", "", "only the ones of this iteration")
		flags.StringVar(&filter.Status, "status", "", "only the ones in this status: pending, which the list has as ready, blocked or waiting, in_progress, done or discarded; or blocked, which is pending or in_progress")
		daysFlags(flags, &filter.Created, &filter.Closed, "done or discarded")
		flags.StringVar(&filter.Only, "only", "", "in place of the table, print only these `sections` of each, in the order in which they were done and then what is open; "+sectionNamesUsage)
		deleted := flags.Bool("deleted", false, "the deleted ones instead, with the status each had")
		if err := parse(flags, args); err != nil {
			return err
		}
		filter.Project = *project
		workspace, err := openWorkspace()
		if err != nil {
			return err
		}
		if *deleted {
			return listDeleted(workspace, filter, noun, *output, stdout)
		}
		items, err := workspace.ReadItems(filter)
		if err != nil {
			return err
		}
		write := writeItems
		if filter.Only != "" {
			write = writeItemsWithSections
		}
		return writeRecord(stdout, *output, items, func() error { return write(stdout, items, noun) })
	}
}

func writeNothingToList(out *printer, noun string) {
	out.printf("There is no %s to list in this project.\n", noun)
}

func writeItems(w io.Writer, items core.Items, noun string) error {
	return writeTable(w, func(out *printer) {
		out.printf("Project %s\n\n", items.Project)
		if len(items.Items) == 0 {
			writeNothingToList(out, noun)
		} else {
			out.printf("NUMBER\tTYPE\tITERATION\tPRIORITY\tSTATUS\tESTIMATE\tTITLE\tNEEDS\n")
		}
		for _, item := range items.Items {
			out.printf("%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\n", numberOf(item.ItemLine), item.Type, item.Iteration, item.Priority, stateInWords(item.State),
				estimate(item.ItemLine), item.Title, numbers(item.Needs))
		}
		writeBlocked(out, "", linesOf(items.Items))
		writeProblems(out, items.Problems)
	})
}

func listDeleted(workspace core.Workspace, filter core.ItemFilter, noun string, output outputFormat, stdout io.Writer) error {
	if filter != (core.ItemFilter{Project: filter.Project, Type: filter.Type}) {
		return misuse{"--deleted lists every deleted one; it takes no other flag but --project and --output"}
	}
	items, err := workspace.ReadDeletedItems(filter.Project, filter.Type)
	if err != nil {
		return err
	}
	return writeRecord(stdout, output, items, func() error { return writeDeletedItems(stdout, items, noun) })
}

func writeDeletedItems(w io.Writer, deleted core.DeletedItems, noun string) error {
	return writeTable(w, func(out *printer) {
		out.printf("Project %s\n\n", deleted.Project)
		if len(deleted.Items) == 0 {
			out.printf("There is no deleted %s in this project.\n", noun)
		} else {
			out.printf("NUMBER\tTYPE\tITERATION\tSTATUS BEFORE\tDELETED\tTITLE\n")
		}
		for _, item := range deleted.Items {
			out.printf("%d\t%s\t%d\t%s\t%s\t%s\n", item.Number, item.Type, item.Iteration, stateInWords(item.StatusBeforeDeletion), core.LocalTime(item.DeletedAt), item.Title)
		}
	})
}

func linesOf(items []core.ListedItem) []core.ItemLine {
	lines := make([]core.ItemLine, len(items))
	for n, item := range items {
		lines[n] = item.ItemLine
	}
	return lines
}

func showIteration(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("show iteration", flag.ContinueOnError)
	project := projectFlag(flags)
	output := outputFlag(flags)
	only := onlyFlag(flags)
	err := parse(flags, args, numberArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = "The tracks have only what is open in the iteration. What is after a \">\" waits for all that is right before it, also when " +
			"it does so through an item of another iteration, and what no line puts in sequence can go in parallel. A number in more than one line is the " +
			"same item, which waits for what is before it in each of them. NEEDS also has what is of other iterations."
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	iteration, err := workspace.ReadIteration(*project, flags.Arg(0), "")
	if err != nil {
		return err
	}
	if *only != "" {
		return shown{iterationType, iteration.Number, iteration.Title, "", iteration.Problems, iteration.Sections, iteration.IsUnreadable}.write(stdout, *output, *only)
	}
	record := struct {
		core.WholeIteration
		OtherSections []core.Section `json:"other_sections,omitempty"`
	}{iteration, withoutField(iteration.Sections)}
	return writeRecord(stdout, *output, record, func() error { return writeIteration(stdout, iteration) })
}

func writeIteration(w io.Writer, iteration core.WholeIteration) error {
	if err := writeStateOfIteration(w, iteration); err != nil {
		return err
	}
	// The text stays out of the table, which would change its tabs and the spaces at the end of its lines.
	out := printer{w: w}
	writeSections(&out, iteration.Sections)
	writeProblems(&out, iteration.Problems)
	if iteration.IsBrokenElsewhere {
		out.printf("\nThe priorities and the dependencies are judged once every file of the project is right; run xp check, which shows what to correct.\n")
	} else {
		writeProposals(&out, iteration.Proposals, iteration.IsUnjudged)
	}
	return out.err
}

func writeStateOfIteration(w io.Writer, iteration core.WholeIteration) error {
	return writeTable(w, func(out *printer) {
		out.printf("Iteration %d: %s\nStatus: %s\nCreated: %s\n", iteration.Number, iteration.Title, iteration.Status, core.LocalTime(iteration.CreatedAt))
		if iteration.ClosedAt != "" {
			out.printf("Closed: %s, %s\n", core.LocalTime(iteration.ClosedAt), iteration.Ending)
		}
		if iteration.Reason != "" {
			out.printf("Reason: %s\n", iteration.Reason)
		}
		out.printf("File: %s\n", iteration.Path)
		out.printf("\n")
		if len(iteration.Items) == 0 {
			out.printf("There is no story, spike or bug in this iteration.\n")
		} else {
			out.printf("NUMBER\tTYPE\tPRIORITY\tSTATUS\tESTIMATE\tTITLE\tNEEDS\n")
		}
		for _, item := range iteration.Items {
			out.printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n", numberOf(item.ItemLine), item.Type, item.Priority, stateInWords(item.State), estimate(item.ItemLine),
				item.Title, numbers(item.Needs))
		}
		lines := linesOf(iteration.Items)
		writeInProgress(out, "", lines)
		writeBlocked(out, "", lines)
		if len(iteration.Tracks) > 0 {
			out.printf("\nTracks (what is after a \">\" waits for all that is right before it; what no line puts in sequence can go in parallel):\n  %s\n", strings.Join(iteration.Tracks, "\n  "))
		}
	})
}
