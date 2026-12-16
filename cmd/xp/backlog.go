package main

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func writeBacklog(w io.Writer, backlog core.Backlog) error {
	return writeTable(w, func(out *printer) {
		out.printf("Project %s\n\n", backlog.Project)
		if len(backlog.Iterations) == 0 {
			out.printf("There is no open iteration in this project.\n")
		}
		for i, iteration := range backlog.Iterations {
			if i > 0 {
				out.printf("\n")
			}
			out.printf("Iteration %d: %s\n", iteration.Number, iteration.Title)
			if len(iteration.Items) > 0 {
				out.printf("  NUMBER\tTYPE\tSTATUS\tESTIMATE\tTITLE\n")
			}
			for _, item := range iteration.Items {
				out.printf("  %d\t%s\t%s\t%s\t%s\n", item.Number, item.Type, item.Status, estimate(item), item.Title)
			}
			out.printf("  %d done, %d discarded\n", iteration.DoneItems, iteration.DiscardedItems)
		}
		if len(backlog.Iterations) > 0 {
			out.printf("\n")
		}
		out.printf("Closed iterations: %d\n", backlog.ClosedIterations)
		writeProblems(out, backlog.Problems)
	})
}

func estimate(item core.BacklogItem) string {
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
