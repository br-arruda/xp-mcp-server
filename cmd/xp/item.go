package main

import (
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func writeItem(w io.Writer, item core.Item) error {
	out := printer{w: w}
	// An item that is about to be created has no number.
	name := capitalized(item.Type)
	if item.Number != 0 {
		name += " " + strconv.Itoa(item.Number)
	}
	out.printf("# %s: %s\n\n", name, inline(core.TitleInWords(item.Title, item.NeedsRefinement)))
	out.field("Iteration", cmp.Or(numberOfIteration(item.Iteration), "none; it is in the backlog"))
	out.field("Status", item.Status)
	if item.Status == inProgress {
		out.field("Started", whoHas(item.StartedOn, item.StartedBy, item.Holder, item.StartedAt))
	} else if item.StartedAt != "" {
		started := core.LocalTime(item.StartedAt)
		if item.StartedBy != "" {
			started += " by " + item.StartedBy
		}
		out.field("Started", started)
	}
	if item.Blocked != "" {
		out.field("Blocked", core.BlockInWords(item.Blocked, item.BlockedAt))
	}
	if item.ClosedAt != "" {
		out.field("Closed", core.LocalTime(item.ClosedAt))
	}
	if item.DeletedAt != "" {
		out.field("Deleted", core.LocalTime(item.DeletedAt)+", was "+item.StatusBeforeDeletion)
	}
	out.field("Priority", item.Priority)
	out.field("Depends on", numbers(item.DependsOn))
	if item.Points != 0 {
		out.field("Points", strconv.Itoa(item.Points))
	}
	out.field("Time box", item.TimeBox)
	out.field("Tags", strings.Join(item.Tags, ", "))
	out.field("Origin", item.Origin)
	out.field("Repositories", strings.Join(item.Repositories, ", "))
	out.field("Discard reason", item.DiscardReason)
	out.field("File", item.Path)
	if item.Code != nil {
		out.field("Code", placeOf(*item.Code))
		// As a block it is copied whole, with nothing that markdown would change.
		out.printf("\nTo open it:\n\n```\n%s\n```\n", item.Code.Open)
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

func whoHas(host, by string, holder records.Holder, at string) string {
	return cmp.Or(core.StartInWords(host, by, holder, at), "nobody is known to have it")
}

// writeInProgress says below a table who has what, so that no row gets wider for it.
func writeInProgress(out *printer, lines []core.ItemLine) {
	var started []string
	for _, line := range lines {
		// Where and when are only of what is in progress, also when it is blocked.
		if line.State == inProgress || line.StartedAt != "" {
			started = append(started, ofItem(line, whoHas(line.StartedOn, line.StartedBy, line.Holder, line.StartedAt)))
		}
	}
	out.list("**In progress:**", started)
}

func titleOf(line core.ItemLine) string {
	return core.TitleInWords(line.Title, line.NeedsRefinement)
}

func ofItem(line core.ItemLine, said string) string {
	if line.Project != "" {
		return fmt.Sprintf("%s#%d: %s", inline(line.Project), line.Number, inline(said))
	}
	return fmt.Sprintf("%d: %s", line.Number, inline(said))
}

func stateWithReason(state, blocked, at string) string {
	if blocked == "" {
		return stateInWords(state)
	}
	return stateInWords(state) + ": " + core.BlockInWords(blocked, at)
}

func writeBlocked(out *printer, lines []core.ItemLine) {
	var blocked []string
	for _, line := range lines {
		if line.Blocked != "" {
			blocked = append(blocked, ofItem(line, core.BlockInWords(line.Blocked, line.BlockedAt)))
		}
	}
	out.list("**Blocked:**", blocked)
}

func numbers(all []int) string {
	texts := make([]string, len(all))
	for n, number := range all {
		texts[n] = strconv.Itoa(number)
	}
	return strings.Join(texts, ", ")
}

func capitalized(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}
