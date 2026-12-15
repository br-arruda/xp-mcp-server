package main

import (
	"errors"
	"flag"
	"io"
	"text/tabwriter"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

var listings = map[string]subcommand{
	"projects":   listProjects,
	"iterations": listIterations,
	"items":      itemList("items", "", "story or spike"),
	"stories":    itemList("stories", "story", "story"),
	"spikes":     itemList("spikes", "spike", "spike"),
}

var list = byType(listings, "projects, iterations, items, stories or spikes")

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
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	if len(projects.Projects) == 0 {
		out.printf("There is no project in this repository.\n")
	} else {
		out.printf("LABEL\tSTATUS\n")
	}
	for _, project := range projects.Projects {
		out.printf("%s\t%s\n", project.Label, project.Status)
	}
	return errors.Join(out.err, table.Flush())
}

func listIterations(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list iterations", flag.ContinueOnError)
	project := projectFlag(flags)
	output := outputFlag(flags)
	status := flags.String("status", "", "only the iterations in this status: open or closed")
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	iterations, err := workspace.ReadIterations(*project, *status)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, iterations, func() error { return writeIterations(stdout, iterations, *status) })
}

func writeIterations(w io.Writer, iterations core.Iterations, status string) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\n", iterations.Project)
	if len(iterations.Iterations) == 0 {
		if status != "" {
			status += " "
		}
		out.printf("There is no %siteration in this project.\n", status)
	} else {
		out.printf("LABEL\tSTATUS\tENDING\tCLOSED\tPENDING\tIN PROGRESS\tDONE\tDISCARDED\tTITLE\n")
	}
	for _, iteration := range iterations.Iterations {
		out.printf("%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\n", iteration.Label, iteration.Status,
			orDash(iteration.Ending), orDash(iteration.ClosedAt), iteration.PendingItems, iteration.InProgressItems,
			iteration.DoneItems, iteration.DiscardedItems, iteration.Title)
	}
	return errors.Join(out.err, table.Flush())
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
		flags.StringVar(&filter.Status, "status", "", "only the ones in this status: pending, in_progress, done or discarded")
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
		return writeRecord(stdout, *output, items, func() error { return writeItems(stdout, items, noun) })
	}
}

func writeItems(w io.Writer, items core.Items, noun string) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\n", items.Project)
	if len(items.Items) == 0 {
		out.printf("There is no %s to list in this project.\n", noun)
	} else {
		out.printf("LABEL\tTYPE\tITERATION\tSTATUS\tESTIMATE\tTITLE\n")
	}
	for _, item := range items.Items {
		out.printf("%s\t%s\t%s\t%s\t%s\t%s\n", item.Label, item.Type, item.Iteration, item.Status, estimate(item.BacklogItem), item.Title)
	}
	return errors.Join(out.err, table.Flush())
}

func listDeleted(workspace core.Workspace, filter core.ItemFilter, noun string, output outputFormat, stdout io.Writer) error {
	if filter.Iteration != "" || filter.Status != "" {
		return misuse{"--deleted lists every deleted one; it takes neither --iteration nor --status"}
	}
	items, err := workspace.ReadDeletedItems(filter.Project, filter.Type)
	if err != nil {
		return err
	}
	return writeRecord(stdout, output, items, func() error { return writeDeletedItems(stdout, items, noun) })
}

func writeDeletedItems(w io.Writer, deleted core.DeletedItems, noun string) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\n", deleted.Project)
	if len(deleted.Items) == 0 {
		out.printf("There is no deleted %s in this project.\n", noun)
	} else {
		out.printf("LABEL\tTYPE\tITERATION\tSTATUS BEFORE\tDELETED\tTITLE\n")
	}
	for _, item := range deleted.Items {
		out.printf("%s\t%s\t%s\t%s\t%s\t%s\n", item.Label, item.Type, item.Iteration, item.StatusBeforeDeletion, item.DeletedAt, item.Title)
	}
	return errors.Join(out.err, table.Flush())
}
