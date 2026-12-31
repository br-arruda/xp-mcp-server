package records

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

const yamlSpaces = " \t\r\n"

type contents struct {
	title     string
	fields    map[string]string
	sections  map[string]string
	dependsOn []int
	tags      []string
	// As they are written.
	repositories []string
	// How many sections of a closed item are not read, because another has the same name.
	repeated int
	// The fields that have a problem of their own, whose value is for that left empty.
	wrong map[string]bool
	// Why the file of a project does not tell the names of the sections, when it does not.
	untold *Problem
}

type inspection struct {
	document
	file     string
	schema   schema
	written  map[string]int
	held     contents
	problems []Problem
}

// The sections are the headings in use in the project, by the name xp gives to each.
func inspect(file string, content []byte, sections map[string]string) (contents, []Problem) {
	i := inspection{
		file: file, schema: schemaOf(file), written: map[string]int{},
		held: contents{fields: map[string]string{}, sections: map[string]string{}, wrong: map[string]bool{}},
	}
	opened, broken := open(content, i.schema.headings(sections))
	if broken != nil {
		broken.Path = file
		i.held.untold = broken
		return i.held, []Problem{*broken}
	}
	i.document, i.schema = opened, opened.schemaOf(file)
	i.checkFields(opened.fields, i.schema.fields, "")
	i.checkBlocked()
	i.checkTitle()
	i.checkSections(sections)
	if path.Base(file) == projectFile {
		i.checkSectionNames()
		i.held.untold = i.whySectionsAreUntold()
	}
	slices.SortStableFunc(i.problems, func(a, b Problem) int {
		if (a.Line == 0) != (b.Line == 0) {
			return cmp.Compare(b.Line, a.Line)
		}
		return cmp.Compare(a.Line, b.Line)
	})
	return i.held, i.problems
}

func (s schema) headings(names map[string]string) []string {
	if names == nil {
		return nil
	}
	headings := make([]string, len(s.sections))
	for n, section := range s.sections {
		headings[n] = names[section.id]
	}
	return headings
}

func (i *inspection) report(line int, format string, values ...any) {
	i.problems = append(i.problems, Problem{Path: i.file, Line: line, Text: fmt.Sprintf(format, values...)})
}

func (i *inspection) checkFields(mapping *yaml.Node, accepted []field, prefix string) {
	lines := map[string]int{}
	for n := 0; n+1 < len(mapping.Content); n += 2 {
		key, value := mapping.Content[n], mapping.Content[n+1]
		name, line := prefix+key.Value, key.Line+1
		f, known := fieldNamed(accepted, key.Value)
		switch _, seen := lines[key.Value]; {
		case !known:
			i.report(line, "a %s has no field %q; correct its name or remove it: the names are %s", i.schema.record, name, namesOf(accepted))
			continue
		case seen:
			i.report(line, "the field %q is written twice; keep only one", name)
			continue
		}
		lines[key.Value], i.written[name] = line, line
		before := len(i.problems)
		switch {
		case f.fields != nil:
			i.checkGroup(value, f, name)
		case f.numbers:
			i.checkNumbers(value, name)
		case f.words:
			i.checkTags(value, name)
		case f.repositories:
			i.checkRepositories(value, name)
		default:
			i.checkValue(key, value, f, name)
		}
		i.held.wrong[name] = len(i.problems) > before
	}
	for _, f := range accepted {
		if i.held.wrong[prefix+f.name] || i.held.fields[prefix+f.name] != "" || !f.needed.holds(i.held.fields, prefix) {
			continue
		}
		state := "missing"
		if lines[f.name] > 0 {
			state = "empty"
		}
		i.report(lines[f.name], "the field %q is %s; write its value%s", prefix+f.name, state, f.needed.because(prefix))
	}
}

// Who wrote the field with nothing in it forgot the reason, or meant to take it out.
func (i *inspection) checkBlocked() {
	if i.written[blocked] > 0 && i.held.fields[blocked] == "" && !i.held.wrong[blocked] {
		i.report(i.written[blocked], "the field %q is empty; write what the %s waits for, or take it out", blocked, i.schema.record)
	}
}

func (n need) because(prefix string) string {
	if n.always {
		return ""
	}
	return fmt.Sprintf(", because %q is %s", prefix+n.field, n.is)
}

func (i *inspection) checkGroup(value *yaml.Node, f field, name string) {
	switch {
	case value.Kind == yaml.MappingNode:
		i.checkFields(value, f.fields, name+".")
	case value.Tag != "!!null":
		i.report(value.Line+1, "the field %q needs its own fields below it, with spaces before each: %s", name, namesOf(f.fields))
	}
}

func (i *inspection) checkValue(key, value *yaml.Node, f field, name string) {
	if value.Kind != yaml.ScalarNode {
		i.report(value.Line+1, "the field %q holds a list, a group of fields or a reference; write one value after its colon", name)
		return
	}
	if comment := commentOf(key, value); f.correct == nil && value.Style == 0 && comment != "" {
		i.report(value.Line+1, "the text of %q is cut at %q, which YAML takes for a comment; put the whole text between quotes", name, comment)
		return
	}
	if line := i.joinedItem(value); line > 0 {
		i.report(line, "this line starts like an item of a list, but YAML joined it to the text of %q; write the text on one line, or correct the spaces before it", name)
		return
	}
	text := value.Value
	if value.Tag == "!!null" || strings.TrimSpace(text) == "" {
		return
	}
	if f.correct != nil {
		if correction := f.correct(text); correction != "" {
			i.report(value.Line+1, "the field %q is %q; write %s", name, text, correction)
			return
		}
	}
	i.held.fields[name] = text
}

// The comment of a name is beside its value only when there is none: a value may be on the next line.
func commentOf(key, value *yaml.Node) string {
	if value.Tag == "!!null" {
		return cmp.Or(value.LineComment, key.LineComment)
	}
	return value.LineComment
}

// YAML folds the lines of a text without quotes into one, so only the lines of the file still tell
// a dash that started one.
func (i *inspection) joinedItem(value *yaml.Node) int {
	if value.Style != 0 {
		return 0
	}
	rest := value.Value
	text := strings.Trim(string([]rune(i.lines[value.Line])[value.Column-1:]), yamlSpaces)
	for n := value.Line + 1; n < i.closing && !strings.HasPrefix(text, rest); n++ {
		rest = strings.Trim(strings.TrimPrefix(rest, text), yamlSpaces)
		text = strings.Trim(i.lines[n], yamlSpaces)
		if strings.HasPrefix(text, "- ") {
			return n + 1
		}
	}
	return 0
}

func (i *inspection) checkSections(names map[string]string) {
	if len(i.schema.sections) == 0 {
		return
	}
	found := i.outline()
	hiding := found.problems()
	for _, problem := range hiding {
		i.report(problem.Line, "%s", problem.Text)
	}
	if names == nil {
		return
	}
	for _, wanted := range i.schema.sections {
		title := "## " + names[wanted.id]
		first := true
		line := 0
		for _, s := range found.sections {
			if !s.isNamed(names[wanted.id]) {
				continue
			}
			if !first && wanted.needed == (need{}) && !IsOpen(i.held.fields["status"]) {
				// It was free text when the item was closed, and a closed item is not corrected. One more is another item.
				i.held.repeated++
				continue
			}
			if !first {
				i.report(s.heading+1, "the section %q is written twice; join the two", title)
				continue
			}
			first, line = false, s.heading+1
			i.held.sections[wanted.id] = i.read(s)
		}
		if i.held.sections[wanted.id] != "" || !wanted.needed.holds(i.held.fields, "") {
			continue
		}
		state := "empty"
		if first && len(hiding) > 0 {
			continue
		} else if first {
			state = "missing"
		}
		i.report(line, "the section %q is %s; write its heading and, below it, its text%s", title, state, wanted.needed.because(""))
	}
	i.checkDecisions(names[decisions])
}

// The field and the section may come from two hosts, or from a person.
func (i *inspection) checkDecisions(heading string) {
	if i.held.fields[decisions] != "" && i.held.sections[decisions] != "" {
		i.report(i.written[decisions], "the field %q says %s, and the section %q has some; take out the one that is wrong",
			decisions, NoDecisions, "## "+heading)
	}
}

func (i *inspection) checkSectionNames() {
	names := settingsIn(i.held.fields).Sections
	ids := slices.Sorted(maps.Keys(names))
	for n, id := range ids {
		line := i.written[sectionsField+"."+id]
		if !canBeHeading(names[id]) {
			i.report(line, "the name of the section %q, %q, cannot be a heading; write it on one line, with no # at its start, "+
				"no # alone at its end and no spaces around it", id, names[id])
			continue
		}
		for _, other := range ids[:n] {
			if strings.EqualFold(names[id], names[other]) {
				unset := id
				if line > 0 {
					unset = other
				}
				i.report(max(line, i.written[sectionsField+"."+other]),
					"the sections %q and %q have the same name, %q; give another to one of them under sections, such as %q", other, id, names[id], unset+": Another name")
				break
			}
		}
	}
}

func canBeHeading(name string) bool {
	read := outlineOf([]string{"## " + name + "\n"}, 0).sections
	return !strings.HasPrefix(name, "#") && len(read) == 1 && read[0].name == name
}

// A group with a name that is not known may be the one of the sections, misspelled, and the name of
// a section may be outside its group.
func (i *inspection) whySectionsAreUntold() *Problem {
	content := i.fields.Content
	for n := 0; n < len(content); n += 2 {
		key, end := content[n], i.closing
		if n+2 < len(content) {
			end = content[n+2].Line
		}
		_, known := fieldNamed(i.schema.fields, key.Value)
		_, isSection := englishSections[key.Value]
		if key.Value != sectionsField && !isSection && (known || content[n+1].Kind != yaml.MappingNode) {
			continue
		}
		for _, problem := range i.problems {
			if problem.Line > key.Line && problem.Line <= end {
				return &problem
			}
		}
	}
	return nil
}
