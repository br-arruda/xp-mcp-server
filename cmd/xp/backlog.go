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
	if len(backlog.Iterations) == 0 {
		out.printf("There is no open iteration in this project.\n")
	}
	for i, iteration := range backlog.Iterations {
		if i > 0 {
			out.printf("\n")
		}
		out.printf("Iteration %s: %s\n", iteration.Label, iteration.Title)
		if len(iteration.Stories) > 0 {
			out.printf("  LABEL\tSTATUS\tPOINTS\tTITLE\n")
		}
		for _, story := range iteration.Stories {
			out.printf("  %s\t%s\t%s\t%s\n", story.Label, story.Status, points(story.Points), story.Title)
		}
		out.printf("  %d done, %d discarded\n", iteration.DoneStories, iteration.DiscardedStories)
	}
	return errors.Join(out.err, table.Flush())
}

func points(value any) string {
	switch points := value.(type) {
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
