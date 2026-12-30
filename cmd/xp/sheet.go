package main

import (
	"cmp"
	"encoding/csv"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const (
	csvFormat outputFormat = "csv"
	tsvFormat outputFormat = "tsv"
)

func (f outputFormat) isOfSheets() bool { return f == csvFormat || f == tsvFormat }

// sheet is a list for a program that reads tables. Its columns have the names of the JSON, and are there also when empty.
type sheet struct {
	columns []string
	rows    [][]string
}

// The lines end only in a line feed, for with UseCRLF the package csv also changes the ends of line inside a text.
func (s sheet) write(w io.Writer, format outputFormat) error {
	writer := csv.NewWriter(w)
	if format == tsvFormat {
		writer.Comma = '\t'
	}
	return writer.WriteAll(append([][]string{s.columns}, s.rows...))
}

func writeList(w io.Writer, format outputFormat, record any, inSheet sheet, problems []string, asText func() error) error {
	if !format.isOfSheets() {
		return writeRecord(w, format, record, asText)
	}
	toCorrect = problems
	err := writeData(w, func(data io.Writer) error { return inSheet.write(data, format) })
	answerIsLost = err != nil
	return err
}

var columnsOfEveryItem = []string{"points", "time_box", "title", "needs", "tags", "started_on", "started_by", "agent", "worktree", "branch", "started_at", "blocked", "blocked_at", "needs_refinement"}

func cellsOfEveryItem(item core.ItemLine) []string {
	points, needsRefinement := "", ""
	if item.Points > 0 {
		points = strconv.Itoa(item.Points)
	}
	if item.NeedsRefinement {
		needsRefinement = "true"
	}
	return []string{points, item.TimeBox, item.Title, strings.ReplaceAll(numbers(item.Needs), ",", ""), strings.Join(item.Tags, " "),
		item.StartedOn, item.StartedBy, item.Agent, item.Worktree, item.Branch, item.StartedAt, item.Blocked, item.BlockedAt, needsRefinement}
}

func sheetOfItems(items []core.ListedItem) sheet {
	made := sheet{columns: slices.Concat([]string{"number", "type", "iteration", "priority", "status"}, columnsOfEveryItem)}
	for _, item := range items {
		made.rows = append(made.rows, slices.Concat([]string{strconv.Itoa(item.Number), item.Type, numberOfIteration(item.Iteration), item.Priority, item.Status},
			cellsOfEveryItem(item.ItemLine)))
	}
	return made
}

func sheetOfDeletedItems(items []core.DeletedItem) sheet {
	made := sheet{columns: []string{"number", "type", "iteration", "title", "status_before_deletion", "deleted_at"}}
	for _, item := range items {
		made.rows = append(made.rows, []string{strconv.Itoa(item.Number), item.Type, numberOfIteration(item.Iteration), item.Title, item.StatusBeforeDeletion, item.DeletedAt})
	}
	return made
}

func sheetOfIterations(iterations []core.ListedIteration) sheet {
	made := sheet{columns: []string{"number", "title", "status", "created_at", "closed_at", "ending", "reason", "path",
		"points", "points_done", "items_without_estimate", "pending_items", "in_progress_items", "done_items", "discarded_items", "blocked_items"}}
	for _, one := range iterations {
		made.rows = append(made.rows, []string{strconv.Itoa(one.Number), one.Title, one.Status, one.CreatedAt, one.ClosedAt, one.Ending, one.Reason, one.Path,
			strconv.Itoa(one.Points), strconv.Itoa(one.PointsDone), strconv.Itoa(one.ItemsWithoutEstimate), strconv.Itoa(one.PendingItems), strconv.Itoa(one.InProgressItems), strconv.Itoa(one.DoneItems), strconv.Itoa(one.DiscardedItems), strconv.Itoa(one.BlockedItems)})
	}
	return made
}

func sheetOfProjects(projects []core.ListedProject) sheet {
	made := sheet{columns: []string{"label"}}
	for _, project := range projects {
		made.rows = append(made.rows, []string{project.Label})
	}
	return made
}

// sheetOfBacklog has in state what the JSON says by the group of the item, and fills in the type, the priority and the
// status, which the JSON leaves out when they are the usual ones.
func sheetOfBacklog(backlog core.Backlog, order sortOrder) sheet {
	return sheetOfBacklogItems(order.itemsOf(backlog))
}

func sheetOfEveryBacklog(backlogs []core.Backlog, order sortOrder) sheet {
	items := order.itemsOfEvery(backlogs)
	return sheetOfBacklogItems(items).withProjects(func(row int) string { return items[row].Project })
}

func sheetOfBacklogItems(items []core.BacklogItem) sheet {
	made := sheet{columns: slices.Concat([]string{"number", "type", "iteration", "priority", "state", "status"}, columnsOfEveryItem)}
	for _, item := range items {
		made.rows = append(made.rows, slices.Concat([]string{strconv.Itoa(item.Number), typeOf(item), numberOfIteration(item.Iteration), priorityOf(item), cmp.Or(item.State, "unknown_status"), statusOf(item)},
			cellsOfEveryItem(item.ItemLine)))
	}
	return made
}

func statusOf(item core.BacklogItem) string {
	switch item.State {
	case "", inProgress:
		return item.State
	}
	return cmp.Or(item.Status, "pending")
}
