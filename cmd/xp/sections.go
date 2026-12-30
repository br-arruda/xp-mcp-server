package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func writeSections(out *printer, sections []core.Section) {
	for _, section := range sections {
		if section.Heading != "" {
			out.printf("\n## %s\n", section.Heading)
		}
		if section.Text != "" {
			out.printf("\n%s\n", section.Text)
		}
	}
}

func withoutField(sections []core.Section) []core.Section {
	return slices.DeleteFunc(slices.Clone(sections), func(section core.Section) bool { return section.HasField })
}

func onlyFlag(flags *flag.FlagSet) *string {
	return flags.String("only", "", "print only these `sections` below the title, "+sectionNamesUsage)
}

const sectionNamesUsage = "by their headings or by the names that xp gives them, such as decisions,result"

// shown is what is printed of any record when only some of its sections are asked for.
type shown struct {
	recordType      string
	number          int
	title           string
	needsRefinement bool
	version         string
	problems        []string
	sections        []core.Section
	isUnreadable    bool
}

func (s shown) write(w io.Writer, format outputFormat, only string) error {
	names, err := core.NamesOfSections(only, s.sections, s.hasNo)
	if err != nil {
		return err
	}
	chosen := core.ChooseSections(s.sections, names)
	record := struct {
		Type            string `json:"type"`
		Number          int    `json:"number"`
		Title           string `json:"title"`
		NeedsRefinement bool   `json:"needs_refinement,omitempty"`
		// It goes with the sections, because a change of them needs it.
		Version  string   `json:"version,omitempty"`
		Problems []string `json:"problems,omitempty"`
		core.ChosenSections
	}{s.recordType, s.number, s.title, s.needsRefinement, s.version, s.problems, chosen}
	return writeRecord(w, format, record, inMarkdown(w, func(w io.Writer) error {
		out := printer{w: w}
		out.printf("# %s %d: %s\n", capitalized(s.recordType), s.number, inline(core.TitleInWords(s.title, s.needsRefinement)))
		writeSections(&out, chosen.InOrder)
		writeProblems(&out, s.problems)
		return out.err
	}))
}

func (s shown) hasNo(name string) error {
	if s.isUnreadable {
		command := "xp show"
		if s.recordType == iterationType {
			command += " " + iterationType
		}
		return fmt.Errorf("the sections of %s %d cannot be read; %s %d says what to correct in its file", s.recordType, s.number, command, s.number)
	}
	there := core.Headings(s.sections)
	if there == "" {
		return fmt.Errorf("%s %d has no section %q, nor any other", s.recordType, s.number, name)
	}
	return fmt.Errorf("%s %d has no section %q; it has %s", s.recordType, s.number, name, there)
}

// The title is a heading, as those of the sections of its item are, so that each item stands out from the one before.
func writeItemsWithSections(w io.Writer, items core.Items, noun string) error {
	out := printer{w: w}
	out.printf("# Project %s\n", inline(items.Project))
	if len(items.Items) == 0 {
		writeNothingToList(&out, items.Project, noun)
	}
	for _, item := range items.Items {
		out.printf("\n# %s %d: %s%s\n", capitalized(item.Type), item.Number, inline(titleOf(item.ItemLine)), inline(unlessDone(item)))
		writeSections(&out, item.InOrder)
		if item.IsUnreadable {
			out.printf("\nIts sections cannot be read; what to correct in its file is below.\n")
		}
		// Of what is not done, its state already tells why.
		if item.Status == "done" && len(item.MissingSections) > 0 {
			out.printf("\nIt has no %s.\n", quoted(item.MissingSections, " and no "))
		}
	}
	writeProblems(&out, items.Problems)
	return out.err
}

func unlessDone(item core.ListedItem) string {
	if item.Status == "done" {
		return ""
	}
	return " (" + stateWithReason(item.State, item.Blocked, item.BlockedAt) + ")"
}

func quoted(names []string, between string) string {
	quotes := make([]string, len(names))
	for n, name := range names {
		quotes[n] = strconv.Quote(name)
	}
	return strings.Join(quotes, between)
}
