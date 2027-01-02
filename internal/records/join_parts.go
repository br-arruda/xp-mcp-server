package records

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// JoinLines joins two texts that came from one by their lines, as git does. When it cannot, it answers
// false and the text with what each side has between marks.
type JoinLines func(base, ours, theirs string) (text string, clean bool, err error)

// Join joins two versions of a record that came from one by its fields and its sections: what only one
// side changed is taken as it is there, with the comments and the line ends, and what both changed
// differently is a conflict, except where the text of one section joins by its lines. Nothing else goes
// by the lines, which know no section: they would put in one what the other side removed with another.
func Join(base, ours, theirs []byte, lines JoinLines) ([]byte, bool, error) {
	texts, chosen := inOneStyle(string(base), string(ours), string(theirs))
	text, clean, err := joinTexts(withTheFirstBlock(withTheLastUpdate(texts)), lines)
	return []byte(chosen.put(text, clean)), clean, err
}

func joinTexts(texts [3]string, lines JoinLines) (string, bool, error) {
	versions, areRecords := partsOf(texts)
	if !areRecords {
		return lines(texts[0], texts[1], texts[2])
	}
	return joinParts(versions, joinWork(versions, texts), lines)
}

// style is how the lines of a file end, which is joined apart from what they say.
type style struct {
	end      string
	lastEnds bool
	isMixed  bool
}

func inOneStyle(base, ours, theirs string) ([3]string, style) {
	texts := [3]string{base, ours, theirs}
	var styles [3]style
	mixed := false
	for n, text := range texts {
		windows := strings.Count(text, "\r\n")
		styles[n] = style{end: "\n", lastEnds: strings.HasSuffix(text, "\n")}
		if windows > 0 {
			styles[n].end = "\r\n"
			mixed = mixed || windows != strings.Count(text, "\n")
		}
	}
	chosen := styles[1]
	if base != "" && styles[0].end == styles[1].end {
		chosen.end = styles[2].end
	}
	if base != "" && styles[0].lastEnds == styles[1].lastEnds {
		chosen.lastEnds = styles[2].lastEnds
	}
	if mixed {
		chosen.end, chosen.isMixed = "\n", true
	}
	for n, text := range texts {
		if !mixed {
			texts[n] = strings.ReplaceAll(text, "\r\n", "\n")
		}
		if text == "" || styles[n].lastEnds {
			continue
		}
		// With a \n alone, a \r that ends the text would become half of the line end.
		if mixed && strings.HasSuffix(text, "\r") {
			texts[n] += "\r"
		}
		texts[n] += "\n"
	}
	return texts, chosen
}

func (s style) put(text string, clean bool) string {
	if clean && !s.lastEnds {
		text = strings.TrimSuffix(text, "\n")
		if s.isMixed {
			text = strings.TrimSuffix(text, "\r")
		}
	}
	// Files of one kind were joined with every \r\n made \n, so a \r before a \n is of the text.
	if !s.isMixed && s.end == "\n" {
		return strings.ReplaceAll(text, "\r\n", "\r\r\n")
	}
	return withLineEnds(text, s.end)
}

// part is a field, a section, or what is between them, by a name that is the same in each version. A
// group of fields has the parts of its own.
type part struct {
	name, text string
	inner      []part
	isSection  bool
}

// partsOf takes the three versions apart in the same way, or tells that one of them is not a record.
func partsOf(texts [3]string) (versions [3][]part, areRecords bool) {
	var fields, body [3][]part
	var all [3]part
	hasSections := true
	for n, text := range texts {
		if text == "" {
			continue
		}
		d, broken := open([]byte(text), nil)
		if broken != nil {
			return versions, false
		}
		fields[n] = append(d.partsOfFields(1), part{name: "the closing line", text: d.lines[d.closing]})
		if isNamedTwice(fields[n]) {
			return versions, false
		}
		body[n] = d.partsOfBody()
		hasSections = hasSections && len(d.outline().problems()) == 0 && !isNamedTwice(body[n])
		all[n] = part{name: "the text", text: strings.Join(d.lines[d.closing+1:], "")}
	}
	for n := range versions {
		if !hasSections {
			body[n] = []part{all[n]}
		}
		versions[n] = append(fields[n], body[n]...)
	}
	return versions, true
}

func isNamedTwice(parts []part) bool {
	names := map[string]bool{}
	for _, p := range parts {
		if names[p.name] || isNamedTwice(p.inner) {
			return true
		}
		names[p.name] = true
	}
	return false
}

// What is between two fields, as a comment, goes by the name of the second.
func (d document) partsOfFields(first int) []part {
	var parts []part
	if first == 1 {
		parts = []part{{name: "the first line", text: d.lines[0]}}
	}
	for n := 0; n < len(d.fields.Content); n += 2 {
		key, value := d.fields.Content[n], d.fields.Content[n+1]
		end := d.endOf(n)
		field := part{name: "field " + key.Value, text: strings.Join(d.lines[key.Line:end], "")}
		if value.Kind == yaml.MappingNode && len(value.Content) > 0 && value.Content[0].Line > key.Line {
			group := document{lines: d.lines, closing: end, fields: value}
			inside := value.Content[0].Line
			field.inner = append([]part{{name: "the name", text: strings.Join(d.lines[key.Line:inside], "")}}, group.partsOfFields(inside)...)
		}
		parts = append(parts, part{name: "before " + key.Value, text: strings.Join(d.lines[first:key.Line], "")}, field)
		first = end
	}
	return append(parts, part{name: "after the fields", text: strings.Join(d.lines[first:d.closing], "")})
}

// The empty lines before a heading go with it, so that a section more at the end is no change of the last.
func (d document) partsOfBody() []part {
	var parts []part
	first, name := d.closing+1, "the text"
	if line, isTitle := d.titleAt(); isTitle {
		parts, first = append(parts, part{name: "the title", text: strings.Join(d.lines[first:line+1], "")}), line+1
	}
	for _, s := range d.outline().sections {
		start := s.heading
		for start > first && strings.TrimSpace(d.lines[start-1]) == "" {
			start--
		}
		parts = append(parts, part{name: name, text: strings.Join(d.lines[first:start], ""), isSection: true})
		first, name = start, "section "+strings.ToLower(s.name)
	}
	end := len(d.lines)
	for end > first && strings.TrimSpace(d.lines[end-1]) == "" {
		end--
	}
	return append(parts, part{name: name, text: strings.Join(d.lines[first:end], ""), isSection: true},
		part{name: "the last lines", text: strings.Join(d.lines[end:], "")})
}

// A group of fields inside another has no work to join.
func joinParts(versions [3][]part, work *joinedWork, lines JoinLines) (joined string, clean bool, err error) {
	clean = true
	for _, name := range order(versions) {
		if work.has(name) {
			text, isClean, err := work.take(name, lines)
			if err != nil {
				return "", false, err
			}
			joined, clean = joined+text, clean && isClean
			continue
		}
		var found [3]part
		for n, parts := range versions {
			if at := slices.IndexFunc(parts, func(p part) bool { return p.name == name }); at >= 0 {
				found[n] = parts[at]
			}
		}
		join := joinPart
		if name == "field "+tagsField {
			join = joinTags
		} else if name == "field "+iterationField && isMovedAndConcluded(versions) {
			join = inConflict
		}
		text, isClean, err := join(found, lines)
		if err != nil {
			return "", false, err
		}
		joined, clean = joined+text, clean && isClean
	}
	return joined, clean, nil
}

// Joined field by field, the item would be done in an iteration where nobody did it.
func isMovedAndConcluded(versions [3][]part) bool {
	changes := func(side int, name string) bool { return textOf(versions[side], name) != textOf(versions[0], name) }
	for side, other := range map[int]int{1: 2, 2: 1} {
		if changes(side, "field "+iterationField) && !changes(other, "field "+iterationField) &&
			changes(other, "field closed_at") && !changes(side, "field closed_at") {
			return true
		}
	}
	return false
}

func textOf(parts []part, name string) string {
	for _, p := range parts {
		if p.name == name {
			return p.text
		}
	}
	return ""
}

// The lines join what only one side changed, so they get a text that both did.
func inConflict(versions [3]part, lines JoinLines) (string, bool, error) {
	return lines("neither\n", versions[1].text, versions[2].text)
}

func joinPart(versions [3]part, lines JoinLines) (string, bool, error) {
	base, ours, theirs := versions[0], versions[1], versions[2]
	switch {
	case ours.text == theirs.text || theirs.text == base.text:
		return ours.text, true, nil
	case ours.text == base.text:
		return theirs.text, true, nil
	case theirs.isSection && onlyLostItsReturn(base.text, theirs.text):
		return ours.text, true, nil
	case ours.isSection && onlyLostItsReturn(base.text, ours.text):
		return theirs.text, true, nil
	case len(ours.inner) > 0 && len(theirs.inner) > 0:
		return joinParts([3][]part{base.inner, ours.inner, theirs.inner}, nil, lines)
	case ours.text != "" && theirs.text != "" && !ours.isSection:
		// From nothing, whatever is not the same is a conflict.
		return lines("", ours.text, theirs.text)
	}
	return lines(base.text, ours.text, theirs.text)
}

// A section written after a text that ends the file in a lone \r makes that \r a part of the line end, which is no
// change that a person made to the text before it.
func onlyLostItsReturn(base, side string) bool {
	text, endsInReturn := strings.CutSuffix(base, "\r\r\n")
	return endsInReturn && side == text+"\r\n"
}

// order answers the names of all the parts as they come on the side that changed their order, with
// each that only the other side has after the one that it comes after there.
func order(versions [3][]part) []string {
	var names [3][]string
	for n, parts := range versions {
		for _, p := range parts {
			names[n] = append(names[n], p.name)
		}
	}
	all, others := names[1], names[2]
	if comeInTheSameOrder(names[0], all) && !comeInTheSameOrder(names[0], others) {
		all, others = others, all
	}
	at := 0
	for _, name := range others {
		if found := slices.Index(all, name); found >= 0 {
			at = found + 1
			continue
		}
		all = slices.Insert(all, at, name)
		at++
	}
	return all
}

func comeInTheSameOrder(a, b []string) bool {
	within := func(of []string) func(string) bool {
		return func(name string) bool { return !slices.Contains(of, name) }
	}
	return slices.Equal(slices.DeleteFunc(slices.Clone(a), within(b)), slices.DeleteFunc(slices.Clone(b), within(a)))
}
