package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func writeBacklog(w io.Writer, backlog core.Backlog) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\n", backlog.Project)
	if len(backlog.Iterations) == 0 {
		out.printf("There is no open iteration in this project.\n")
	}
	for i, iteration := range backlog.Iterations {
		if i > 0 {
			out.printf("\n")
		}
		out.printf("Iteration %s: %s\n", iteration.Label, iteration.Title)
		if len(iteration.Items) > 0 {
			out.printf("  LABEL\tTYPE\tSTATUS\tESTIMATE\tTITLE\n")
		}
		for _, item := range iteration.Items {
			out.printf("  %s\t%s\t%s\t%s\t%s\n", item.Label, item.Type, item.Status, estimate(item), item.Title)
		}
		out.printf("  %d done, %d discarded\n", iteration.DoneItems, iteration.DiscardedItems)
	}
	if len(backlog.Iterations) > 0 {
		out.printf("\n")
	}
	out.printf("Closed iterations: %d\n", backlog.ClosedIterations)
	return errors.Join(out.err, table.Flush())
}

func writeDeletedItems(w io.Writer, deleted core.DeletedItems) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\n", deleted.Project)
	if len(deleted.Items) == 0 {
		out.printf("There is no deleted story or spike in this project.\n")
	} else {
		out.printf("Deleted stories and spikes, with the status each had:\n")
		out.printf("  LABEL\tTYPE\tITERATION\tSTATUS\tDELETED\tTITLE\n")
	}
	for _, item := range deleted.Items {
		out.printf("  %s\t%s\t%s\t%s\t%s\t%s\n", item.Label, item.Type, item.Iteration, item.StatusBeforeDeletion, item.DeletedAt, item.Title)
	}
	return errors.Join(out.err, table.Flush())
}

func estimate(item core.BacklogItem) string {
	if item.TimeBox != "" {
		return item.TimeBox
	}
	switch points := item.Points.(type) {
	case nil:
		return "-"
	case float64:
		return strconv.FormatFloat(points, 'f', -1, 64)
	default:
		return fmt.Sprint(points)
	}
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
