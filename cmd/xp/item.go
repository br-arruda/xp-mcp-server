package main

import (
	"cmp"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func writeItem(w io.Writer, item core.Item) error {
	out := printer{w: w}
	// An item that is about to be created has no number.
	name := capitalized(item.Type)
	if item.Number != 0 {
		name += " " + strconv.Itoa(item.Number)
	}
	out.printf("%s: %s\n", name, item.Title)
	out.printf("Iteration: %d\nStatus: %s\n", item.Iteration, item.Status)
	if item.Status == inProgress {
		out.printf("Started: %s\n", whoHas(item.StartedOn, item.StartedBy, item.StartedAt))
	} else if item.StartedAt != "" {
		out.printf("Started: %s", core.LocalTime(item.StartedAt))
		if item.StartedBy != "" {
			out.printf(" by %s", item.StartedBy)
		}
		out.printf("\n")
	}
	if item.Blocked != "" {
		writeField(&out, "Blocked", core.BlockInWords(item.Blocked, item.BlockedAt))
	}
	if item.ClosedAt != "" {
		out.printf("Closed: %s\n", core.LocalTime(item.ClosedAt))
	}
	if item.DeletedAt != "" {
		out.printf("Deleted: %s, was %s\n", core.LocalTime(item.DeletedAt), item.StatusBeforeDeletion)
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
	if item.Code != nil {
		writeField(&out, "Code", placeOf(*item.Code))
		writeField(&out, "To open it", item.Code.Open)
	}
	writeSections(&out, item.Sections)
	writeProblems(&out, item.Problems)
	return out.err
}

func placeOf(code core.SpikeCode) string {
	if code.Commit == "" {
		return code.Folder
	}
	return strings.TrimSpace(code.Folder + " in the commit " + code.Commit + " of the branch " + code.Branch)
}

const inProgress = "in_progress"

func whoHas(host, by, at string) string {
	return cmp.Or(core.StartInWords(host, by, at), "nobody is known to have it")
}

// writeInProgress says below a table who has what, so that no row gets wider for it.
func writeInProgress(out *printer, indent string, lines []core.ItemLine) {
	// Where and when are only of what is in progress, also when it is blocked.
	lines = slices.DeleteFunc(slices.Clone(lines), func(line core.ItemLine) bool { return line.State != inProgress && line.StartedAt == "" })
	if len(lines) == 0 {
		return
	}
	out.printf("\n%sIn progress:\n", indent)
	for _, line := range lines {
		out.printf("%s  %d  %s\n", indent, line.Number, whoHas(line.StartedOn, line.StartedBy, line.StartedAt))
	}
}

func stateWithReason(state, blocked, at string) string {
	if blocked == "" {
		return stateInWords(state)
	}
	return stateInWords(state) + ": " + core.BlockInWords(blocked, at)
}

func writeBlocked(out *printer, indent string, lines []core.ItemLine) {
	heading := "\n" + indent + "Blocked:\n"
	for _, line := range lines {
		if line.Blocked != "" {
			out.printf("%s%s  %d  %s\n", heading, indent, line.Number, core.BlockInWords(line.Blocked, line.BlockedAt))
			heading = ""
		}
	}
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

func capitalized(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}
