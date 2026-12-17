package core

import (
	"os"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// Section is a part of the text of a record. What is before any heading has none.
type Section struct {
	Name    string `json:"-"`
	Heading string `json:"heading,omitempty"`
	Text    string `json:"text"`
	// The answer has it also in a field of its own, named as the section.
	HasField bool `json:"-"`
}

// Why a file could not be read is among the problems of its record.
func (w Workspace) sectionsOf(project records.Project, path string) (sections []Section, isUnread bool) {
	content, err := os.ReadFile(w.pathOf(path))
	if err != nil {
		return nil, true
	}
	inFile, isRead := project.Sections(path, content)
	for _, held := range inFile {
		sections = append(sections, Section{Name: held.Name, Heading: held.Heading, Text: held.Text})
	}
	return sections, !isRead
}

func (w Workspace) sectionsOfItem(project records.Project, held records.Item) (sections []Section, isUnread bool) {
	sections, isUnread = w.sectionsOf(project, held.Path)
	fields := map[string]string{
		"acceptance_criteria": held.AcceptanceCriteria, "uncertainties": held.Uncertainties, "findings": held.Findings,
		decisionsField: held.Decisions, "result": held.Result,
	}
	for n, section := range sections {
		sections[n].HasField = section.Text != "" && section.Text == fields[section.Name]
	}
	// That there were no decisions may be said above the text, in a field.
	isWritten := slices.ContainsFunc(sections, func(s Section) bool { return s.HasField && s.Name == decisionsField })
	if held.Decisions != "" && !isWritten {
		sections = slices.Insert(sections, 0, Section{
			Name: decisionsField, Heading: project.Settings.Sections[decisionsField], Text: held.Decisions, HasField: true,
		})
	}
	return sections, isUnread
}
