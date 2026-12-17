package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type column struct {
	name    string
	text    func(core.BacklogItem) string
	compare func(a, b core.BacklogItem) int
}

var columns = []column{
	{"number", func(item core.BacklogItem) string { return numberOf(item.ItemLine) }, byNumber},
	{"type", func(item core.BacklogItem) string { return records.LetterOf(typeOf(item)) }, func(a, b core.BacklogItem) int {
		return cmp.Compare(slices.Index(itemTypeWords, typeOf(a)), slices.Index(itemTypeWords, typeOf(b)))
	}},
	{"priority", func(item core.BacklogItem) string { return priorityOf(item) }, func(a, b core.BacklogItem) int {
		return cmp.Compare(slices.Index(core.Priorities, priorityOf(a)), slices.Index(core.Priorities, priorityOf(b)))
	}},
	{"status", func(item core.BacklogItem) string { return stateInWords(item.State) }, func(a, b core.BacklogItem) int {
		return cmp.Compare(slices.Index(core.States, a.State), slices.Index(core.States, b.State))
	}},
	{"estimate", estimateInWords, byEstimate},
	{"created", func(item core.BacklogItem) string { return orDash(dayOf(item)) }, func(a, b core.BacklogItem) int {
		return core.InstantOf(a.CreatedAt).Compare(core.InstantOf(b.CreatedAt))
	}},
	{"title", func(item core.BacklogItem) string { return orDash(item.Title) }, func(a, b core.BacklogItem) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	}},
	{"needs", func(item core.BacklogItem) string { return numbers(item.Needs) }, func(a, b core.BacklogItem) int {
		return slices.Compare(a.Needs, b.Needs)
	}},
}

func typeOf(item core.BacklogItem) string { return cmp.Or(item.Type, "story") }

// numberOf marks what has something to correct, which the sentences below the table say.
func numberOf(item core.ItemLine) string {
	if item.ToCorrect {
		return strconv.Itoa(item.Number) + " !"
	}
	return strconv.Itoa(item.Number)
}

func priorityOf(item core.BacklogItem) string { return cmp.Or(item.Priority, "normal") }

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

func estimateInWords(item core.BacklogItem) string {
	switch {
	case item.Type == "spike":
		return orDash(item.TimeBox)
	case item.Points == 0:
		return "-"
	case item.Points == 1:
		return "1 point"
	}
	return strconv.Itoa(item.Points) + " points"
}

// sortOrder is the columns that the backlog is sorted by; with none, it stays in the order in which it is
// to be done.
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

func columnNames() string {
	names := make([]string, len(columns))
	for n, c := range columns {
		names[n] = c.name
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}

func (o sortOrder) sort(items []core.BacklogItem) {
	if len(o) == 0 {
		return
	}
	slices.SortStableFunc(items, func(a, b core.BacklogItem) int {
		for _, column := range o {
			if order := column.compare(a, b); order != 0 {
				return order
			}
		}
		return byNumber(a, b)
	})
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
	isOther := func(item core.BacklogItem) bool { return typeOf(item) != string(*f) }
	for n := range backlog.Iterations {
		iteration := &backlog.Iterations[n]
		for _, state := range []*[]core.BacklogItem{&iteration.InProgress, &iteration.Ready, &iteration.Blocked, &iteration.Waiting, &iteration.UnknownStatus} {
			*state = slices.DeleteFunc(*state, isOther)
		}
	}
	backlog.Iterations = slices.DeleteFunc(backlog.Iterations, func(i core.BacklogIteration) bool { return len(i.Items()) == 0 })
}

// The table has the items of every state together; the other formats keep the states apart.
func writeBacklog(w io.Writer, backlog core.Backlog, order sortOrder, only typeFilter) error {
	return writeTable(w, func(out *printer) {
		out.printf("Project %s\n%s", backlog.Project, validationsLine(backlog.WaitingValidations))
		if len(backlog.Iterations) == 0 {
			out.printf("\nThere is no open %s in this project.\n", cmp.Or(string(only), "iteration"))
		}
		for _, iteration := range backlog.Iterations {
			items := iteration.Items()
			order.sort(items)
			out.printf("\nIteration %d: %s    %d of %d done\n", iteration.Number, iteration.Title, iteration.DoneItems, iteration.DoneItems+iteration.OpenItems)
			if len(items) > 0 {
				out.printf("\n")
				writeRow(out, func(c column) string { return strings.ToUpper(c.name) })
			}
			for _, item := range items {
				writeRow(out, func(c column) string { return c.text(item) })
			}
			lines := make([]core.ItemLine, len(items))
			for n, item := range items {
				lines[n] = item.ItemLine
			}
			writeInProgress(out, "  ", lines)
			writeBlocked(out, "  ", lines)
		}
		writeProblems(out, backlog.Problems)
	})
}

func writeRow(out *printer, text func(column) string) {
	cells := make([]string, len(columns))
	for n, c := range columns {
		cells[n] = text(c)
	}
	out.printf("  %s\n", strings.Join(cells, "\t"))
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
	if len(problems) > 0 {
		out.printf("\nTo correct by hand:\n  %s\n", strings.ReplaceAll(strings.Join(problems, "\n"), "\n", "\n  "))
	}
}

var spacesAtTheEnd = regexp.MustCompile(`(?m) +$`)

func writeTable(w io.Writer, write func(out *printer)) error {
	var aligned strings.Builder
	table := tabwriter.NewWriter(&aligned, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	write(&out)
	if err := errors.Join(out.err, table.Flush()); err != nil {
		return err
	}
	// The last column is empty in most rows.
	_, err := io.WriteString(w, spacesAtTheEnd.ReplaceAllString(aligned.String(), ""))
	return err
}

type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}
