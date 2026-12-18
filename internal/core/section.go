package core

import (
	"os"
	"slices"
	"strconv"
	"strings"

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

// IsNamed takes the heading in the file or the name that xp gives to the section, also with hyphens.
func (s Section) IsNamed(name string) bool {
	return name != "" && (strings.EqualFold(s.Heading, name) || strings.EqualFold(s.Name, strings.ReplaceAll(name, "-", "_")))
}

// NamesOfSections answers the names that were given in one text, with commas between them. One that is of no
// section known is refused.
func NamesOfSections(given string, known []Section, refuse func(name string) error) ([]string, error) {
	isKnown := func(name string) bool {
		return slices.ContainsFunc(known, func(section Section) bool { return section.IsNamed(name) })
	}
	// A heading may have a comma of its own.
	if given = strings.TrimSpace(given); isKnown(given) {
		return []string{given}, nil
	}
	names := strings.Split(given, ",")
	for n, name := range names {
		names[n] = strings.TrimSpace(name)
		if !isKnown(names[n]) {
			return nil, refuse(names[n])
		}
	}
	return names, nil
}

// Headings are for a refusal to say which there are.
func Headings(sections []Section) string {
	var headings []string
	for _, section := range sections {
		if quoted := strconv.Quote(section.Heading); section.Heading != "" && !slices.Contains(headings, quoted) {
			headings = append(headings, quoted)
		}
	}
	return strings.Join(headings, ", ")
}

// ChosenSections is what an answer has of the text of a record when only some of its sections are asked for.
type ChosenSections struct {
	AcceptanceCriteria string    `json:"acceptance_criteria,omitempty"`
	Evidence           string    `json:"evidence,omitempty"`
	Uncertainties      string    `json:"uncertainties,omitempty"`
	Findings           string    `json:"findings,omitempty"`
	Decisions          string    `json:"decisions,omitempty"`
	Result             string    `json:"result,omitempty"`
	OtherSections      []Section `json:"other_sections,omitempty"`
	// All of them, as the file has them.
	InOrder []Section `json:"-"`
}

func ChooseSections(sections []Section, names []string) ChosenSections {
	var chosen ChosenSections
	fields := map[string]*string{
		criteriaField: &chosen.AcceptanceCriteria, evidenceField: &chosen.Evidence, uncertaintiesField: &chosen.Uncertainties, findingsField: &chosen.Findings,
		decisionsField: &chosen.Decisions, resultField: &chosen.Result,
	}
	for _, section := range sections {
		if !slices.ContainsFunc(names, section.IsNamed) {
			continue
		}
		chosen.InOrder = append(chosen.InOrder, section)
		if section.HasField {
			*fields[section.Name] = section.Text
		} else {
			chosen.OtherSections = append(chosen.OtherSections, section)
		}
	}
	return chosen
}

// Why a file could not be read is among the problems of its record.
func (w Workspace) sectionsOf(project records.Project, path string) (sections []Section, isUnreadable bool) {
	content, err := os.ReadFile(w.pathOf(path))
	if err != nil {
		return nil, true
	}
	return sectionsIn(project, path, content)
}

func sectionsIn(project records.Project, path string, content []byte) (sections []Section, isUnreadable bool) {
	inFile, isRead := project.Sections(path, content)
	for _, held := range inFile {
		sections = append(sections, Section{Name: held.Name, Heading: held.Heading, Text: held.Text})
	}
	return sections, !isRead
}

// sectionTexts answers the text of each section that xp reads, by the name that it gives to the section.
func sectionTexts(item records.Item) map[string]string {
	return map[string]string{
		criteriaField: item.AcceptanceCriteria, evidenceField: item.Evidence, uncertaintiesField: item.Uncertainties,
		findingsField: item.Findings, decisionsField: item.Decisions, resultField: item.Result,
	}
}

func (w Workspace) sectionsOfItem(project records.Project, held records.Item) (sections []Section, isUnreadable bool) {
	sections, isUnreadable = w.sectionsOf(project, held.Path)
	fields := sectionTexts(held)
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
	return sections, isUnreadable
}
