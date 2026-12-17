package main

import (
	"slices"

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
