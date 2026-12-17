package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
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
	return flags.String("only", "", "print only these `sections` below the title, by their headings or by the names that xp gives them, such as decisions,result")
}

// shown is what is printed of any record when only some of its sections are asked for.
type shown struct {
	recordType     string
	number         int
	title, version string
	problems       []string
	sections       []core.Section
}

func (s shown) write(w io.Writer, format outputFormat, only string) error {
	var err error
	if s.sections, err = s.named(only); err != nil {
		return err
	}
	return writeRecord(w, format, s.record(), func() error {
		out := printer{w: w}
		out.printf("%s %d: %s\n", capitalized(s.recordType), s.number, s.title)
		writeSections(&out, s.sections)
		writeProblems(&out, s.problems)
		return out.err
	})
}

// The version goes with the sections, because a change of them needs it.
func (s shown) record() map[string]any {
	record := map[string]any{"type": s.recordType, "number": s.number, "title": s.title}
	if s.version != "" {
		record["version"] = s.version
	}
	if len(s.problems) > 0 {
		record["problems"] = s.problems
	}
	for _, section := range s.sections {
		if section.HasField {
			record[section.Name] = section.Text
		}
	}
	if others := withoutField(s.sections); len(others) > 0 {
		record["other_sections"] = others
	}
	return record
}

func (s shown) named(only string) ([]core.Section, error) {
	// A heading may have a comma of its own.
	names := []string{only}
	if !slices.ContainsFunc(s.sections, func(section core.Section) bool { return isNamed(section, only) }) {
		names = strings.Split(only, ",")
	}
	for _, name := range names {
		if !slices.ContainsFunc(s.sections, func(section core.Section) bool { return isNamed(section, name) }) {
			return nil, s.hasNo(strings.TrimSpace(name))
		}
	}
	var chosen []core.Section
	for _, section := range s.sections {
		if slices.ContainsFunc(names, func(name string) bool { return isNamed(section, name) }) {
			chosen = append(chosen, section)
		}
	}
	return chosen, nil
}

func isNamed(section core.Section, name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && (strings.EqualFold(section.Heading, name) || strings.EqualFold(section.Name, strings.ReplaceAll(name, "-", "_")))
}

func (s shown) hasNo(name string) error {
	if len(s.sections) == 0 && len(s.problems) > 0 {
		command := "xp show"
		if s.recordType == iterationType {
			command += " " + iterationType
		}
		return fmt.Errorf("the sections of %s %d cannot be read; %s %d says what to correct in its file", s.recordType, s.number, command, s.number)
	}
	var there []string
	for _, section := range s.sections {
		if section.Heading != "" {
			there = append(there, fmt.Sprintf("%q", section.Heading))
		}
	}
	if len(there) == 0 {
		return fmt.Errorf("%s %d has no section %q, nor any other", s.recordType, s.number, name)
	}
	return fmt.Errorf("%s %d has no section %q; it has %s", s.recordType, s.number, name, strings.Join(there, ", "))
}
