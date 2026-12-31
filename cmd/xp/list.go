package main

import (
	"errors"
	"flag"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var listings = map[string]subcommand{
	"projects":   listProjects,
	"iterations": listIterations,
	"items":      itemList("items", "", "story, spike or bug"),
	"stories":    itemList("stories", "story", "story"),
	"spikes":     itemList("spikes", "spike", "spike"),
	"bugs":       itemList("bugs", "bug", "bug"),
	"criteria":   listCriteria,
	"documents":  listDocuments,
}

var list = byType(listings, "projects, iterations, items, stories, spikes, bugs, criteria or documents")

func listProjects(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list projects", flag.ContinueOnError)
	ofOrganization(flags)
	output := outputFlagOfAList(flags)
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
	return writeList(stdout, *output, projects, sheetOfProjects(projects.Projects), problemsOf(projects), inMarkdown(stdout, func(w io.Writer) error { return writeProjects(w, projects) }))
}

func writeProjects(w io.Writer, projects core.Projects) error {
	out := printer{w: w}
	out.printf("# Projects\n")
	if len(projects.Projects) == 0 {
		out.printf("\nThere is no project in the organization.\n")
	}
	var rows [][]string
	for _, project := range projects.Projects {
		rows = append(rows, []string{project.Label})
	}
	if len(rows) > 0 {
		out.table([]string{"LABEL"}, rows)
	}
	writeProblems(&out, problemsOf(projects))
	return out.err
}

func problemsOf(projects core.Projects) (problems []string) {
	for _, project := range projects.Projects {
		problems = append(problems, project.Problems...)
	}
	return problems
}

func listIterations(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list iterations", flag.ContinueOnError)
	from := sourceFlags(flags)
	output := outputFlagOfAList(flags)
	var filter core.IterationFilter
	flags.StringVar(&filter.Status, "status", "", "only the iterations in this status: open or closed")
	daysFlags(flags, &filter.Created, &filter.Closed, "closed")
	if err := errors.Join(parse(flags, args), from.check()); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read := func(label string) (core.Iterations, error) {
		filter.Project = label
		return workspace.ReadIterations(filter)
	}
	if *from.every {
		every, err := readEvery(workspace, read)
		if err != nil {
			return err
		}
		all := iterationsOfEvery(every.Projects)
		return writeList(stdout, *output, every, sheetOfIterations(all.Iterations).withProjects(func(row int) string { return all.Iterations[row].Project }), all.Problems,
			inMarkdown(stdout, func(w io.Writer) error { return writeIterations(w, all, filter) }))
	}
	iterations, err := read(*from.project)
	if err != nil {
		return err
	}
	return writeList(stdout, *output, iterations, sheetOfIterations(iterations.Iterations), iterations.Problems, inMarkdown(stdout, func(w io.Writer) error { return writeIterations(w, iterations, filter) }))
}

func writeIterations(w io.Writer, iterations core.Iterations, filter core.IterationFilter) error {
	out := printer{w: w}
	out.printf("# %s\n", titleOfProject(iterations.Project))
	if len(iterations.Iterations) == 0 {
		status, ofThoseDays := filter.Status, ""
		if status != "" {
			status += " "
		}
		if filter.Created != (core.Days{}) || filter.Closed != (core.Days{}) {
			ofThoseDays = " of those days"
		}
		out.printf("\nThere is no %siteration%s %s.\n", status, ofThoseDays, inProjects(iterations.Project))
	}
	var rows [][]string
	for _, one := range iterations.Iterations {
		rows = append(rows, []string{strconv.Itoa(one.Number), one.Status, orDash(one.Ending), orDash(core.LocalTime(one.ClosedAt)),
			strconv.Itoa(one.StartedItems), strconv.Itoa(one.ReadyItems), strconv.Itoa(one.BlockedItems), strconv.Itoa(one.WaitingItems),
			strconv.Itoa(one.DoneItems), strconv.Itoa(one.DiscardedItems),
			strconv.Itoa(one.Points), strconv.Itoa(one.PointsDone), strconv.Itoa(one.ItemsWithoutEstimate), one.Title})
	}
	if len(rows) > 0 {
		out.table(withProjects(iterations.Project, []string{numberHeader, statusHeader, "ENDING", "CLOSED", "IN PROGRESS", "READY", "BLOCKED", "WAITING", "DONE", "DISCARDED", "POINTS", "POINTS DONE", "ITEMS WITHOUT ESTIMATE", titleHeader}, rows,
			func(row int) string { return iterations.Iterations[row].Project }))
	}
	writeProblems(&out, iterations.Problems)
	return out.err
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
		from := sourceFlags(flags)
		output := outputFlagOfAList(flags)
		flags.StringVar(&filter.Iteration, "iteration", "", "only the ones of this iteration, or backlog, for the ones that are in none")
		flags.StringVar(&filter.Status, "status", "", "only the ones in this status: pending, which the list has as ready, blocked or waiting, in_progress, done or discarded; or blocked, which is pending or in_progress")
		daysFlags(flags, &filter.Created, &filter.Closed, "done or discarded")
		tagFlag(flags, (*tagFilter)(&filter.Tags))
		flags.StringVar(&filter.Only, "only", "", "in place of the table, print only these `sections` of each, in the order in which they were done and then what is open, with --output text, json or yaml; "+sectionNamesUsage)
		var order sortOrder
		sortFlag(flags, &order, "in place of the order in which the list has them, in every --output and also with --only")
		deleted := flags.Bool("deleted", false, "the deleted ones instead, with the status each had")
		if err := errors.Join(parse(flags, args), from.check(), from.checkSort(order), from.checkIteration(filter.Iteration)); err != nil {
			return err
		}
		if *from.every && filter.Only != "" {
			return invalidValue{"--only prints no table, and so has no column of the project; give --project in place of -" + everyFlag}
		}
		if filter.Only != "" && output.isOfSheets() {
			return invalidValue{"with --only the answer is not a table; use --output text, json or yaml"}
		}
		workspace, err := openWorkspace()
		if err != nil {
			return err
		}
		if *deleted {
			if len(order) > 0 {
				return errDeletedTakesNoOtherFlag
			}
			return listDeleted(workspace, from, filter, noun, *output, stdout)
		}
		read := func(label string) (core.Items, error) {
			filter.Project = label
			return workspace.ReadItems(filter)
		}
		write := writeItems
		if filter.Only != "" {
			write = writeItemsWithSections
		}
		return from.writeItems(stdout, *output, workspace, read, order, sheetOfItems, func(w io.Writer, items core.Items) error { return write(w, items, noun) })
	}
}

func (s source) checkIteration(iteration string) error {
	if *s.every && iteration != "" && iteration != records.Backlog {
		return invalidValue{"an iteration is of one project, so with -" + everyFlag + " --iteration takes only " + records.Backlog}
	}
	return nil
}

func (s source) writeItems(stdout io.Writer, output outputFormat, workspace core.Workspace, read func(label string) (core.Items, error), order sortOrder,
	inSheet func([]core.ListedItem) sheet, asText func(io.Writer, core.Items) error) error {
	if *s.every {
		every, err := readEvery(workspace, read)
		if err != nil {
			return err
		}
		for _, one := range every.Projects {
			order.sortListed(one.Items)
		}
		all := itemsOfEvery(every.Projects)
		order.sortListed(all.Items)
		return writeList(stdout, output, every, inSheet(all.Items).withProjects(func(row int) string { return all.Items[row].Project }), all.Problems,
			inMarkdown(stdout, func(w io.Writer) error { return asText(w, all) }))
	}
	items, err := read(*s.project)
	if err != nil {
		return err
	}
	order.sortListed(items.Items)
	return writeList(stdout, output, items, inSheet(items.Items), items.Problems, inMarkdown(stdout, func(w io.Writer) error { return asText(w, items) }))
}

func writeNothingToList(out *printer, project, noun string) {
	out.printf("\nThere is no %s to list %s.\n", noun, inProjects(project))
}

func writeItems(w io.Writer, items core.Items, noun string) error {
	out := printer{w: w}
	out.printf("# %s\n", titleOfProject(items.Project))
	var rows [][]string
	for _, item := range items.Items {
		rows = append(rows, []string{numberOf(item.ItemLine), item.Type, orDash(numberOfIteration(item.Iteration)), item.Priority, stateInWords(item.State),
			estimate(item.ItemLine), titleOf(item.ItemLine), numbers(item.Needs), tagsOf(item.ItemLine)})
	}
	if len(rows) == 0 {
		writeNothingToList(&out, items.Project, noun)
	} else {
		headers, rows := withLinesIfAny(items.Items, []string{numberHeader, typeHeader, "ITERATION", priorityHeader, statusHeader, estimateHeader, titleHeader, "NEEDS"}, rows)
		headers, rows = withTagsIfAny(items.Items, headers, rows)
		out.table(withProjects(items.Project, headers, rows, func(row int) string { return items.Items[row].Project }))
	}
	writeBlocked(&out, linesOf(items.Items))
	writeProblems(&out, items.Problems)
	return out.err
}

var errDeletedTakesNoOtherFlag = misuse{"--deleted lists every deleted one; it takes no other flag but --project, -A and --output"}

func listDeleted(workspace core.Workspace, from source, filter core.ItemFilter, noun string, output outputFormat, stdout io.Writer) error {
	if !reflect.DeepEqual(filter, core.ItemFilter{Type: filter.Type}) {
		return errDeletedTakesNoOtherFlag
	}
	read := func(label string) (core.DeletedItems, error) { return workspace.ReadDeletedItems(label, filter.Type) }
	if *from.every {
		every, err := readEvery(workspace, read)
		if err != nil {
			return err
		}
		all := deletedOfEvery(every.Projects)
		return writeList(stdout, output, every, sheetOfDeletedItems(all.Items).withProjects(func(row int) string { return all.Items[row].Project }), nil,
			inMarkdown(stdout, func(w io.Writer) error { return writeDeletedItems(w, all, noun) }))
	}
	items, err := read(*from.project)
	if err != nil {
		return err
	}
	return writeList(stdout, output, items, sheetOfDeletedItems(items.Items), nil, inMarkdown(stdout, func(w io.Writer) error { return writeDeletedItems(w, items, noun) }))
}

func writeDeletedItems(w io.Writer, deleted core.DeletedItems, noun string) error {
	out := printer{w: w}
	out.printf("# %s\n", titleOfProject(deleted.Project))
	if len(deleted.Items) == 0 {
		out.printf("\nThere is no deleted %s %s.\n", noun, inProjects(deleted.Project))
		return out.err
	}
	var rows [][]string
	for _, item := range deleted.Items {
		rows = append(rows, []string{strconv.Itoa(item.Number), item.Type, orDash(numberOfIteration(item.Iteration)), stateInWords(item.StatusBeforeDeletion),
			core.LocalTime(item.DeletedAt), item.Title})
	}
	out.table(withProjects(deleted.Project, []string{numberHeader, typeHeader, "ITERATION", "STATUS BEFORE", "DELETED", titleHeader}, rows,
		func(row int) string { return deleted.Items[row].Project }))
	return out.err
}

// withTagsIfAny answers the headers and the rows, whose last cells are the tags, with the column of the tags only when an
// item has some.
func withTagsIfAny(items []core.ListedItem, headers []string, rows [][]string) ([]string, [][]string) {
	if withTags(items, func(item core.ListedItem) core.ItemLine { return item.ItemLine }) {
		return append(headers, strings.ToUpper(tagsColumn)), rows
	}
	for n, row := range rows {
		rows[n] = row[:len(row)-1]
	}
	return headers, rows
}

func tagFlag(flags *flag.FlagSet, tags *tagFilter) {
	flags.Var(tags, "tag", "only the ones that have this `tag`; given more than once, or with commas, the ones that have all of them")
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
		return shown{iterationType, iteration.Number, iteration.Title, false, "", iteration.Problems, iteration.Sections, iteration.IsUnreadable}.write(stdout, *output, *only)
	}
	record := struct {
		core.WholeIteration
		OtherSections []core.Section `json:"other_sections,omitempty"`
	}{iteration, withoutField(iteration.Sections)}
	return writeRecord(stdout, *output, record, inMarkdown(stdout, func(w io.Writer) error { return writeIteration(w, iteration) }))
}

func writeIteration(w io.Writer, iteration core.WholeIteration) error {
	out := printer{w: w}
	writeStateOfIteration(&out, iteration)
	writeSections(&out, iteration.Sections)
	writeProblems(&out, iteration.Problems)
	if iteration.IsBrokenElsewhere {
		out.printf("\nThe priorities and the dependencies are judged once every file of the project is right; run `xp check`, which shows what to correct.\n")
	} else {
		writeProposals(&out, iteration.Proposals, iteration.IsUnjudged)
	}
	return out.err
}

func writeStateOfIteration(out *printer, iteration core.WholeIteration) {
	out.printf("# Iteration %d: %s\n\n", iteration.Number, inline(iteration.Title))
	out.field("Status", iteration.Status)
	out.field("Created", core.LocalTime(iteration.CreatedAt))
	if iteration.ClosedAt != "" {
		out.field("Closed", core.LocalTime(iteration.ClosedAt)+", "+iteration.Ending)
	}
	out.field("Reason", iteration.Reason)
	out.field("Points", pointsDone(iteration.IterationPoints, ""))
	out.field("File", iteration.Path)
	var rows [][]string
	for _, item := range iteration.Items {
		rows = append(rows, []string{numberOf(item.ItemLine), item.Type, item.Priority, stateInWords(item.State), estimate(item.ItemLine), titleOf(item.ItemLine), numbers(item.Needs),
			tagsOf(item.ItemLine)})
	}
	if len(rows) == 0 {
		out.printf("\nThere is no story, spike or bug in this iteration.\n")
	} else {
		out.table(withTagsIfAny(iteration.Items, []string{numberHeader, typeHeader, priorityHeader, statusHeader, estimateHeader, titleHeader, "NEEDS"}, rows))
	}
	lines := linesOf(iteration.Items)
	writeInProgress(out, lines)
	writeBlocked(out, lines)
	out.list("**Tracks** (what is after a `>` waits for all that is right before it; what no line puts in sequence can go in parallel):", iteration.Tracks)
}
