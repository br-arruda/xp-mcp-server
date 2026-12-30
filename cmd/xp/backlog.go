package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type column struct {
	name    string
	text    func(core.BacklogItem) string
	compare func(a, b core.BacklogItem) int
}

var columns = []column{
	{projectColumn, func(item core.BacklogItem) string { return item.Project }, func(a, b core.BacklogItem) int { return strings.Compare(a.Project, b.Project) }},
	{"number", func(item core.BacklogItem) string { return numberOf(item.ItemLine) }, byNumber},
	{"type", func(item core.BacklogItem) string { return records.LetterOf(typeOf(item)) }, func(a, b core.BacklogItem) int {
		return cmp.Compare(slices.Index(itemTypeWords, typeOf(a)), slices.Index(itemTypeWords, typeOf(b)))
	}},
	{iterationColumn, func(item core.BacklogItem) string { return orDash(numberOfIteration(item.Iteration)) }, func(a, b core.BacklogItem) int {
		return cmp.Or(cmp.Compare(strconv.FormatBool(a.Iteration == 0), strconv.FormatBool(b.Iteration == 0)), cmp.Compare(a.Iteration, b.Iteration))
	}},
	{"priority", func(item core.BacklogItem) string { return priorityOf(item) }, func(a, b core.BacklogItem) int {
		return cmp.Compare(slices.Index(core.Priorities, priorityOf(a)), slices.Index(core.Priorities, priorityOf(b)))
	}},
	{"status", func(item core.BacklogItem) string { return stateInWords(item.State) }, func(a, b core.BacklogItem) int {
		return cmp.Compare(slices.Index(core.States, a.State), slices.Index(core.States, b.State))
	}},
	{"estimate", func(item core.BacklogItem) string { return estimate(item.ItemLine) }, byEstimate},
	{"created", func(item core.BacklogItem) string { return orDash(dayOf(item)) }, func(a, b core.BacklogItem) int {
		return core.InstantOf(a.CreatedAt).Compare(core.InstantOf(b.CreatedAt))
	}},
	{"title", func(item core.BacklogItem) string { return orDash(titleOf(item.ItemLine)) }, func(a, b core.BacklogItem) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	}},
	{"needs", func(item core.BacklogItem) string { return numbers(item.Needs) }, func(a, b core.BacklogItem) int {
		return slices.Compare(a.Needs, b.Needs)
	}},
	{tagsColumn, func(item core.BacklogItem) string { return tagsOf(item.ItemLine) }, func(a, b core.BacklogItem) int {
		return slices.Compare(a.Tags, b.Tags)
	}},
}

const (
	iterationColumn = "iteration"
	tagsColumn      = "tags"
)

// numberOfIteration answers nothing for what is in the backlog.
func numberOfIteration(number int) string {
	if number == 0 {
		return ""
	}
	return strconv.Itoa(number)
}

func tagsOf(item core.ItemLine) string { return strings.Join(item.Tags, ", ") }

// withTags has the column of the tags only where an item has some, so that who uses none sees the table as it was.
func withTags[T any](lines []T, line func(T) core.ItemLine) bool {
	return slices.ContainsFunc(lines, func(each T) bool { return len(line(each).Tags) > 0 })
}

func typeOf(item core.BacklogItem) string { return cmp.Or(item.Type, "story") }

// numberOf marks what has something to correct, which the sentences below the table say.
func numberOf(item core.ItemLine) string {
	if item.ToCorrect {
		return strconv.Itoa(item.Number) + " !"
	}
	return strconv.Itoa(item.Number)
}

func priorityOf(item core.BacklogItem) string { return cmp.Or(item.Priority, core.NormalPriority) }

func byNumber(a, b core.BacklogItem) int { return cmp.Compare(a.Number, b.Number) }

// The stories come first, by their points, then the spikes, by the text of their time box, and then what
// has no estimate, as the bugs.
func byEstimate(a, b core.BacklogItem) int {
	group := func(item core.BacklogItem) int {
		return slices.Index([]bool{item.Points > 0, item.TimeBox != "", true}, true)
	}
	return cmp.Or(cmp.Compare(group(a), group(b)), cmp.Compare(a.Points, b.Points), strings.Compare(a.TimeBox, b.TimeBox))
}

func stateInWords(state string) string { return orDash(strings.ReplaceAll(state, "_", " ")) }

func dayOf(item core.BacklogItem) string {
	day, _, _ := strings.Cut(core.LocalTime(item.CreatedAt), " ")
	return day
}

// sortOrder is the columns that the items are sorted by; with none, they stay in the order in which they are
// to be done, by iteration.
type sortOrder []column

func (o *sortOrder) String() string { return "" }

func (o *sortOrder) Set(value string) error {
	for name := range strings.SplitSeq(value, ",") {
		name = strings.TrimSpace(name)
		n := slices.IndexFunc(columns, func(c column) bool { return c.name == name })
		if n < 0 {
			return fmt.Errorf("unknown column %q; use %s", name, columnNames())
		}
		*o = append(*o, columns[n])
	}
	return nil
}

func sortFlag(flags *flag.FlagSet, order *sortOrder, inWhat string) {
	flags.Var(order, "sort", "`columns` to sort by, such as status,iteration,priority, "+inWhat+": "+columnNames())
}

func columnNames() string {
	var names []string
	for _, c := range columns {
		if c.name != projectColumn {
			names = append(names, c.name)
		}
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last] + "; with -" + everyFlag + ", also " + projectColumn
}

func (o sortOrder) sort(items []core.BacklogItem) {
	if len(o) > 0 {
		slices.SortStableFunc(items, o.compare)
	}
}

func (o sortOrder) sortListed(items []core.ListedItem) {
	if len(o) == 0 {
		return
	}
	inBacklog := func(item core.ListedItem) core.BacklogItem {
		return core.BacklogItem{ItemLine: item.ItemLine, Type: item.Type, Priority: item.Priority, CreatedAt: item.CreatedAt, Iteration: item.Iteration}
	}
	slices.SortStableFunc(items, func(a, b core.ListedItem) int { return o.compare(inBacklog(a), inBacklog(b)) })
}

func (o sortOrder) compare(a, b core.BacklogItem) int {
	for _, column := range o {
		if order := column.compare(a, b); order != 0 {
			return order
		}
	}
	return byNumber(a, b)
}

// typeFilter is the type of the only items to show; with none, every type is shown.
type typeFilter string

func (f *typeFilter) String() string { return string(*f) }

func (f *typeFilter) Set(value string) error {
	for _, word := range itemTypeWords {
		if value == word || value == records.LetterOf(word) {
			*f = typeFilter(word)
			return nil
		}
	}
	return errors.New("use story, spike or bug, or the letter S, K or B")
}

func (f *typeFilter) apply(backlog *core.Backlog) {
	if *f == "" {
		return
	}
	leaveOut(backlog, func(item core.BacklogItem) bool { return typeOf(item) != string(*f) })
}

func leaveOut(backlog *core.Backlog, isOther func(core.BacklogItem) bool) {
	for n := range backlog.Iterations {
		for _, state := range backlog.Iterations[n].Groups() {
			*state = slices.DeleteFunc(*state, isOther)
		}
	}
	backlog.Iterations = slices.DeleteFunc(backlog.Iterations, func(i core.BacklogIteration) bool { return len(i.Items()) == 0 })
	backlog.Unplanned = slices.DeleteFunc(backlog.Unplanned, isOther)
}

// tagFilter is the tags that every item shown has; with none, every item is shown.
type tagFilter []string

func (f *tagFilter) String() string { return strings.Join(*f, ",") }

func (f *tagFilter) Set(value string) error {
	tags, err := records.Tags(strings.Split(value, ","))
	*f = append(*f, tags...)
	return err
}

func (f tagFilter) apply(backlog *core.Backlog) {
	if len(f) == 0 {
		return
	}
	leaveOut(backlog, func(item core.BacklogItem) bool { return !item.HasTags(f) })
}

func (o sortOrder) itemsOf(backlog core.Backlog) []core.BacklogItem {
	var all []core.BacklogItem
	for _, iteration := range backlog.Iterations {
		all = append(all, iteration.Items()...)
	}
	all = append(all, backlog.Unplanned...)
	o.sort(all)
	return all
}

// The table has the items of every state together; JSON and YAML keep the states apart.
func writeBacklog(w io.Writer, backlog core.Backlog, order sortOrder, only typeFilter, tags tagFilter) error {
	out := printer{w: w}
	out.printf("# %s\n%s", titleOfProject(backlog.Project), validationsLine(backlog.WaitingValidations, ""))
	switch isFound := len(backlog.Iterations)+len(backlog.Unplanned) > 0; {
	case !isFound && (len(tags) > 0 || only != ""):
		writeNothingOpen(&out, backlog.Project, only, tags)
	case len(backlog.Iterations) == 0 && len(tags) == 0 && only == "":
		out.printf("\nThere is no open iteration in this project.\n")
	}
	if backlog.NextIsRefinement {
		out.printf("\nNext comes the refinement of %d, and not its code.\n", backlog.Next)
	}
	all := order.itemsOf(backlog)
	isOneTable := len(order) > 0
	shown := columnsFor(all, func(name string) bool { return name == projectColumn || name == iterationColumn && !isOneTable })
	if isOneTable {
		if len(all) == 0 && len(backlog.Iterations) > 0 {
			writeNothingOpen(&out, backlog.Project, "", nil)
		}
		writeTableOfItems(&out, shown, all)
	} else {
		for _, iteration := range backlog.Iterations {
			out.printf("\n## Iteration %d: %s\n\n%d of %d done, %s\n", iteration.Number, inline(iteration.Title), iteration.DoneItems,
				iteration.DoneItems+iteration.OpenItems, pointsDone(iteration.IterationPoints, "points "))
			writeTableOfItems(&out, shown, iteration.Items())
		}
		writeUnplanned(&out, shown, backlog)
	}
	writeProblems(&out, backlog.Problems)
	return out.err
}

func writeNothingOpen(out *printer, project string, only typeFilter, tags tagFilter) {
	with := ""
	if len(tags) > 0 {
		with = " with the tags " + strings.Join(tags, ", ")
	}
	out.printf("\nThere is no open %s%s %s.\n", cmp.Or(string(only), "item"), with, inProjects(project))
}

func columnsFor(items []core.BacklogItem, isLeftOut func(name string) bool) []column {
	hasTags := withTags(items, func(item core.BacklogItem) core.ItemLine { return item.ItemLine })
	return slices.DeleteFunc(slices.Clone(columns), func(c column) bool { return isLeftOut(c.name) || c.name == tagsColumn && !hasTags })
}

// An iteration is of one project, and so is what is next, so there is no table for each iteration, and only the JSON says
// what is next.
func writeEveryBacklog(w io.Writer, backlogs []core.Backlog, order sortOrder, only typeFilter, tags tagFilter) error {
	out := printer{w: w}
	validations := 0
	var problems, cut []string
	backlogs = slices.Clone(backlogs)
	for n := range backlogs {
		backlog := &backlogs[n]
		validations += backlog.WaitingValidations
		problems = append(problems, backlog.Problems...)
		if len(order) > 0 {
			continue
		}
		if backlog.CutUnplanned(""); backlog.UnplannedCut != "" {
			cut = append(cut, fmt.Sprintf("Of project %s, %d items are in no iteration, and only the first %d are here; to see all, `xp list items -%s --iteration backlog`.",
				inline(backlog.Project), backlog.UnplannedItems, len(backlog.Unplanned), everyFlag))
		}
	}
	out.printf("# %s\n%s", titleOfProject(""), validationsLine(validations, " -"+everyFlag))
	items := order.itemsOfEvery(backlogs)
	if len(items) == 0 {
		writeNothingOpen(&out, "", only, tags)
	}
	writeTableOfItems(&out, columnsFor(items, func(string) bool { return false }), items)
	for _, sentence := range cut {
		out.printf("\n%s\n", sentence)
	}
	writeProblems(&out, problems)
	return out.err
}

func writeUnplanned(out *printer, shown []column, backlog core.Backlog) {
	if backlog.UnplannedItems == 0 {
		return
	}
	backlog.CutUnplanned("`xp list items --iteration backlog`")
	noun := "items"
	if backlog.UnplannedItems == 1 {
		noun = "item"
	}
	out.printf("\n## Backlog\n\n%d %s in no iteration", backlog.UnplannedItems, noun)
	if backlog.UnplannedCut != "" {
		out.printf("; %s", backlog.UnplannedCut)
	}
	out.printf("\n")
	writeTableOfItems(out, shown, backlog.Unplanned)
}

func writeTableOfItems(out *printer, shown []column, items []core.BacklogItem) {
	headers, rows := make([]string, len(shown)), make([][]string, len(items))
	lines := make([]core.ItemLine, len(items))
	for n, c := range shown {
		headers[n] = strings.ToUpper(c.name)
		for row, item := range items {
			rows[row] = append(rows[row], c.text(item))
		}
	}
	for n, item := range items {
		lines[n] = item.ItemLine
	}
	if len(items) > 0 {
		out.table(headers, rows)
	}
	writeInProgress(out, lines)
	writeBlocked(out, lines)
}

// pointsDone says how many items have no estimate, so that the sum is not read as whole when it is not.
func pointsDone(points core.IterationPoints, noun string) string {
	done := fmt.Sprintf("%d of %d %sdone", points.PointsDone, points.Points, noun)
	switch points.ItemsWithoutEstimate {
	case 0:
		return done
	case 1:
		return done + ", 1 item without estimate"
	}
	return fmt.Sprintf("%s, %d items without estimate", done, points.ItemsWithoutEstimate)
}

func estimate(item core.ItemLine) string {
	if item.TimeBox != "" {
		return item.TimeBox
	}
	if item.Points == 0 {
		return "-"
	}
	return strconv.Itoa(item.Points)
}

func writeProblems(out *printer, problems []string) {
	out.list("**To correct by hand:**", inEachLine(problems))
}

func inEachLine(texts []string) []string {
	lines := make([]string, len(texts))
	for n, each := range texts {
		lines[n] = inline(each)
	}
	return lines
}
