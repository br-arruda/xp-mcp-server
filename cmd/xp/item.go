package main

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

var knownFields = []struct{ field, name string }{
	{"points", "Points"},
	{"time_box", "Time box"},
	{"theme", "Theme"},
	{"origin", "Origin"},
	{"acceptance_criteria", "Acceptance criteria"},
	{"uncertainties", "Uncertainties"},
	{"discovery", "Discovery"},
	{"discard_reason", "Discard reason"},
}

func writeItem(w io.Writer, item core.Item) error {
	out := printer{w: w}
	out.printf("%s %s: %s\n", capitalized(item.Type), item.Label, item.Title)
	out.printf("Iteration: %s\nStatus: %s\n", item.Iteration, item.Status)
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
	if item.TextPlace != nil {
		out.printf("Text: %s\n", item.TextPlace.Path)
	}
	others := maps.Clone(item.Document)
	for _, known := range knownFields {
		if value, given := others[known.field]; given {
			delete(others, known.field)
			writeField(&out, known.name, value)
		}
	}
	for _, field := range slices.Sorted(maps.Keys(others)) {
		writeField(&out, field, others[field])
	}
	return out.err
}

func writeField(out *printer, name string, value any) {
	if list, isList := value.([]any); isList {
		out.printf("%s:\n", name)
		for _, entry := range list {
			out.printf("  - %s\n", text(out, entry))
		}
		return
	}
	out.printf("%s: %s\n", name, text(out, value))
}

func text(out *printer, value any) string {
	if text, isText := value.(string); isText {
		return text
	}
	encoded, err := json.Marshal(value)
	out.err = errors.Join(out.err, err)
	return string(encoded)
}

func capitalized(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}
