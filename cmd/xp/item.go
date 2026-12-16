package main

import (
	"io"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func writeItem(w io.Writer, item core.Item) error {
	out := printer{w: w}
	out.printf("%s %d: %s\n", capitalized(item.Type), item.Number, item.Title)
	out.printf("Iteration: %d\nStatus: %s\n", item.Iteration, item.Status)
	if item.StartedAt != "" {
		out.printf("Started: %s", item.StartedAt)
		if item.StartedBy != "" {
			out.printf(" by %s", item.StartedBy)
		}
		out.printf("\n")
	}
	if item.ClosedAt != "" {
		out.printf("Closed: %s\n", item.ClosedAt)
	}
	if item.DeletedAt != "" {
		out.printf("Deleted: %s, was %s\n", item.DeletedAt, item.StatusBeforeDeletion)
	}
	writeField(&out, "Priority", item.Priority)
	writeField(&out, "Depends on", numbers(item.DependsOn))
	if item.Points != 0 {
		writeField(&out, "Points", strconv.Itoa(item.Points))
	}
	writeField(&out, "Time box", item.TimeBox)
	writeField(&out, "Theme", item.Theme)
	writeField(&out, "Origin", item.Origin)
	writeField(&out, "Discard reason", item.DiscardReason)
	writeField(&out, "File", item.Path)
	writeSection(&out, "Acceptance criteria", item.AcceptanceCriteria)
	writeSection(&out, "Uncertainties", item.Uncertainties)
	writeSection(&out, "Findings", item.Findings)
	writeProblems(&out, item.Problems)
	return out.err
}

func numbers(all []int) string {
	texts := make([]string, len(all))
	for n, number := range all {
		texts[n] = strconv.Itoa(number)
	}
	return strings.Join(texts, ", ")
}

func writeField(out *printer, name, value string) {
	if value != "" {
		out.printf("%s: %s\n", name, value)
	}
}

func writeSection(out *printer, name, text string) {
	if text != "" {
		out.printf("\n%s:\n%s\n", name, text)
	}
}

func capitalized(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}
