package records

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

var quotedText = regexp.MustCompile(`^(?:'(?:[^']|'')*'|"(?s:[^"\\]|\\.)*")`)

type Edit struct {
	kind  editKind
	name  string
	value any
}

type editKind int

const (
	setField editKind = iota
	removeField
	setSection
	setBody
	setTitle
)

// SetField writes a text, a number, the numbers of other items, tags, or a whole group of the settings.
func SetField(name string, value any) Edit {
	return Edit{kind: setField, name: name, value: value}
}

func RemoveField(name string) Edit {
	return Edit{kind: removeField, name: name}
}

// SetSection takes the name xp gives to the section, whatever its heading in the project is.
func SetSection(name, text string) Edit {
	return Edit{kind: setSection, name: name, value: text}
}

// SetTitle writes each line break of the title as <br>.
func SetTitle(title string) Edit { return Edit{kind: setTitle, value: title} }

// SetBody replaces all that is below the title, byte by byte.
func SetBody(text string) Edit {
	return Edit{kind: setBody, value: text}
}

// Change applies the edits together, and refuses them all when they would bring a problem that the
// file does not have yet.
func (p Project) Change(file string, content []byte, edits ...Edit) ([]byte, error) {
	headings := schemaOf(file).headings(p.Settings.Sections)
	_, before := inspect(file, content, p.Settings.Sections)
	var texts []given
	for _, edit := range edits {
		d, broken := open(content, headings)
		if broken != nil {
			broken.Path = file
			return nil, *broken
		}
		var err error
		switch edit.kind {
		case setField:
			err = d.setField(schemaOf(file), edit.name, edit.value)
		case removeField:
			d.removeField(edit.name)
		case setSection:
			text := textToWrite(edit.name, fmt.Sprint(edit.value))
			texts = append(texts, given{edit.name, text})
			err = p.setSection(&d, d.schemaOf(file), edit.name, text)
		case setTitle:
			err = d.setTitle(fmt.Sprint(edit.value))
		case setBody:
			err = p.setBody(&d, schemaOf(file), fmt.Sprint(edit.value))
		}
		if problem, isProblem := errors.AsType[Problem](err); isProblem && problem.Path == "" {
			problem.Path = file
			return nil, problem
		}
		if err != nil {
			return nil, err
		}
		content = []byte(strings.Join(d.lines, ""))
	}
	if err := p.refuse(file, content, before, texts); err != nil {
		return nil, err
	}
	return content, nil
}

// A carriage return alone ends no line.
func lineEnd(line string) string {
	switch {
	case strings.HasSuffix(line, "\r\n"):
		return "\r\n"
	case strings.HasSuffix(line, "\n"):
		return "\n"
	}
	return ""
}

func (d *document) replace(first, end int, text string) {
	d.lines = slices.Replace(d.lines, first, end, text)
}

// It returns the place of the field among the nodes, or a negative number.
func (d *document) find(name string) int {
	return indexOfName(d.fields, name)
}

// The empty lines and the comments before the next field are not part of this one, but a line that
// looks like a comment inside a block of text is.
func (d *document) endOf(n int) int {
	end := d.closing
	if n+2 < len(d.fields.Content) {
		end = d.fields.Content[n+2].Line
	}
	parent, last := d.fields, d.fields.Content[n+1]
	for len(last.Content) > 0 {
		parent, last = last, last.Content[len(last.Content)-1]
	}
	first := d.fields.Content[n].Line + 1
	// YAML may put a value that nobody wrote on a line after its field.
	if last.Tag != "!!null" && last.Line < end {
		first = last.Line + 1 + strings.Count(quotedText.FindString(d.from(last)), "\n")
	}
	if isBlock(last) {
		end = d.endOfBlock(last, parent, end)
	}
	for ; end > first; end-- {
		line := strings.TrimRight(d.lines[end-1], yamlSpaces)
		if !isBlock(last) {
			line = strings.TrimLeft(line, yamlSpaces)
		}
		if line != "" && line[0] != '#' {
			break
		}
	}
	return end
}

// What a value has may be some lines below its anchor and its tag, which is where YAML says that it starts.
var (
	aboveValue  = regexp.MustCompile(`^(?:[&!]\S*|#.*|\s)*`)
	markOfBlock = regexp.MustCompile(aboveValue.String() + `[|>][-+]?([1-9]?)`)
)

// indentOf answers the spaces before each entry of a collection.
func (d *document) indentOf(collection *yaml.Node) int {
	if below := strings.Count(aboveValue.FindString(d.from(collection)), "\n"); below > 0 {
		line := d.lines[collection.Line+below]
		return len(line) - len(strings.TrimLeft(line, " "))
	}
	return collection.Column - 1
}

// endOfBlock answers the line after a block of text, which goes on while the lines are indented as it, and what starts
// with # is then of the text.
func (d *document) endOfBlock(text, parent *yaml.Node, end int) int {
	mark, indent := markOfBlock.FindStringSubmatch(d.from(text)), 0
	if mark[1] != "" {
		indent = d.indentOf(parent) + int(mark[1][0]-'0')
	}
	for n := text.Line + 1 + strings.Count(mark[0], "\n"); n < end; n++ {
		line := strings.TrimRight(d.lines[n], yamlSpaces)
		if line == "" {
			continue
		}
		spaces := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			indent = max(spaces, d.indentOf(parent)+1)
		}
		if spaces < indent {
			return n
		}
	}
	return end
}

func (d *document) from(node *yaml.Node) string {
	first := string([]rune(d.lines[node.Line])[node.Column-1:])
	return first + strings.Join(d.lines[node.Line+1:d.closing], "")
}

func (d *document) removeField(name string) {
	if n := d.find(name); n >= 0 {
		d.lines = slices.Delete(d.lines, d.fields.Content[n].Line, d.endOf(n))
	}
}

func (d *document) setField(accepted schema, name string, value any) error {
	f, _ := fieldNamed(accepted.fields, name)
	n := d.find(name)
	if f.fields != nil {
		return d.setGroup(n, f, value)
	}
	text := fmt.Sprint(value)
	switch list := value.(type) {
	case []int:
		text = listed(list)
	case []string:
		text = listedTags(list)
	}
	if n < 0 {
		written, err := f.write(text, false)
		d.replace(d.closing, d.closing, name+": "+written+lineEnd(d.lines[0]))
		return err
	}
	node, end := d.fields.Content[n+1], d.endOf(n)
	comment := d.commentBeside(n, f, end)
	written, err := f.write(text, comment != "")
	if f.isList() {
		d.replace(d.fields.Content[n].Line, end, name+": "+written+comment+lineEnd(d.lines[end-1]))
		return err
	}
	before := d.lines[node.Line][:node.Column-1]
	if strings.HasSuffix(before, ":") {
		before += " "
	}
	d.replace(node.Line, end, before+written+comment+lineEnd(d.lines[end-1]))
	return err
}

// What YAML took for a comment after a text without quotes was part of the text to who wrote it.
func (d *document) commentBeside(n int, f field, end int) string {
	node := d.fields.Content[n+1]
	comment := commentOf(d.fields.Content[n], node)
	if comment == "" || f.correct == nil && node.Style == 0 {
		return ""
	}
	line := d.lines[end-1]
	if isBlock(node) {
		line = d.lines[node.Line]
	}
	line = strings.TrimRight(line, "\r\n")
	at := strings.LastIndex(line, comment)
	if at < 0 {
		return ""
	}
	before := strings.TrimRight(line[:at], yamlSpaces)
	return line[len(before):]
}

func (d *document) setGroup(n int, f field, value any) error {
	if !utf8.ValidString(fmt.Sprint(value)) {
		return fmt.Errorf("a text of the field %q has bytes that are not UTF-8 text; give it in UTF-8", f.name)
	}
	first, end := d.closing, d.closing
	if n >= 0 {
		first, end = d.fields.Content[n].Line, d.endOf(n)
	}
	written, err := yaml.Dump(map[string]any{f.name: value}, yaml.WithLineWidth(-1))
	if err != nil {
		return err
	}
	if n >= 0 {
		if written, err = withComments(d.lines[first:end], f, written); err != nil {
			return err
		}
	}
	d.replace(first, end, withLineEnds(string(written), lineEnd(d.lines[0])))
	return nil
}

// The lines of the old group are read by themselves, because YAML may also give it the comments around it, which stay in the
// file, and with no empty line, because YAML loses some of the comments that are between them. A reference to what is above
// cannot be read so: it is a problem that the new group corrects, and is no reason to refuse it.
func withComments(old []string, f field, written []byte) ([]byte, error) {
	var lines strings.Builder
	for _, line := range old {
		if text := strings.TrimRight(line, yamlSpaces); text != "" {
			lines.WriteString(text + "\n")
		}
	}
	was, broken := parseFields(lines.String())
	if broken != nil {
		return written, nil
	}
	var is yaml.Node
	if err := yaml.Unmarshal(written, &is); err != nil {
		return nil, err
	}
	group := is.Content[0]
	keepComments(was.Content[0], was.Content[1], group.Content[0], group.Content[1], f)
	return yaml.Dump(&is, yaml.WithLineWidth(-1))
}

func keepComments(oldKey, old, key, value *yaml.Node, f field) {
	key.HeadComment = joinComments(key.HeadComment, oldKey.HeadComment)
	key.FootComment = joinComments(oldKey.FootComment, old.FootComment)
	if value.Kind != yaml.MappingNode {
		keepCommentsOfValue(oldKey, old, key, value, f)
		return
	}
	key.LineComment = cmp.Or(oldKey.LineComment, old.LineComment)
	if old.Kind != yaml.MappingNode {
		return
	}
	above, last := old.HeadComment, key
	for n := 0; n+1 < len(old.Content); n += 2 {
		oldName, oldValue := old.Content[n], old.Content[n+1]
		at := indexOfName(value, oldName.Value)
		if at < 0 {
			above = joinComments(above, commentsApart(oldName), commentsApart(oldValue))
			continue
		}
		last = value.Content[at]
		last.HeadComment, above = above, ""
		entry, _ := fieldNamed(f.fields, oldName.Value)
		keepComments(oldName, oldValue, last, value.Content[at+1], entry)
	}
	last.FootComment = joinComments(last.FootComment, above)
}

func keepCommentsOfValue(oldKey, old, key, value *yaml.Node, f field) {
	comment, between := commentOf(oldKey, old), oldKey.LineComment
	if old.Tag == "!!null" {
		between = ""
	}
	isText := f.correct == nil
	switch {
	case comment == "":
	case isBlock(old), isBlock(value) && old.Style != 0:
		between = joinComments(between, comment)
	case !isText || old.Style != 0:
		value.LineComment = comment
		if isText && value.Style == 0 {
			value.Style = yaml.SingleQuotedStyle
		}
	}
	key.HeadComment = joinComments(key.HeadComment, between, old.HeadComment)
}

func isBlock(node *yaml.Node) bool {
	return node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
}

func indexOfName(mapping *yaml.Node, name string) int {
	for n := 0; n+1 < len(mapping.Content); n += 2 {
		if mapping.Content[n].Value == name {
			return n
		}
	}
	return -1
}

// A comment beside a value goes away with it.
func commentsApart(node *yaml.Node) string {
	comments := []string{node.HeadComment}
	for _, each := range node.Content {
		comments = append(comments, commentsApart(each))
	}
	return joinComments(append(comments, node.FootComment)...)
}

func joinComments(comments ...string) string {
	return strings.Join(slices.DeleteFunc(comments, func(comment string) bool { return comment == "" }), "\n")
}

func withLineEnds(text, end string) string {
	return strings.ReplaceAll(text, "\n", end)
}

func (p Project) setSection(d *document, accepted schema, name, text string) error {
	wanted := slices.IndexFunc(accepted.sections, func(s neededSection) bool { return s.id == name })
	if wanted < 0 {
		return fmt.Errorf("a %s has no section %q", accepted.record, name)
	}
	if p.untold != nil {
		return p.sectionsUnknown()
	}
	heading, newLine := p.Settings.Sections[name], lineEnd(d.lines[0])
	text = withLineEnds(text, newLine)
	o := d.outline()
	found := o.sections
	n := slices.IndexFunc(found, func(s section) bool { return s.isNamed(heading) })
	for _, problem := range o.problems() {
		if n < 0 || problem.Line > found[n].heading && problem.Line <= found[n].end {
			return problem
		}
	}
	if text == "" && !accepted.sections[wanted].needed.always {
		if n >= 0 {
			d.removeSection(found[n])
		}
		return nil
	}
	if n < 0 {
		d.endLastLine(newLine)
		d.replace(len(d.lines), len(d.lines), newLine+"## "+heading+newLine+newLine+text+newLine)
		return nil
	}
	first, end := d.textOf(found[n])
	if first < end {
		d.replace(first, end, text+lineEnd(d.lines[end-1]))
		return nil
	}
	after := ""
	if found[n].end < len(d.lines) {
		after = newLine
	} else {
		d.endLastLine(newLine)
	}
	d.replace(found[n].heading+1, found[n].end, newLine+text+newLine+after)
	return nil
}

func textToWrite(section, text string) string {
	text = withoutEmptyLinesAround(text)
	if section == acceptanceCriteria {
		return MarkCriteria(text, nil, nil, "")
	}
	return text
}

func (d *document) removeSection(s section) {
	first := s.heading
	if s.end == len(d.lines) {
		_, first = withoutEmpty(d.lines, d.closing+1, s.heading)
	}
	d.lines = slices.Delete(d.lines, first, s.end)
}

func (p Project) setBody(d *document, accepted schema, text string) error {
	if len(accepted.sections) > 0 && p.untold != nil {
		return p.sectionsUnknown()
	}
	start := d.textStart(accepted)
	if lineEnd(d.lines[start-1]) == "" {
		d.lines[start-1] += lineEnd(d.lines[0])
	}
	d.replace(start, len(d.lines), text)
	return nil
}

func (d *document) endLastLine(newLine string) {
	if last := len(d.lines) - 1; lineEnd(d.lines[last]) == "" {
		d.lines[last] += newLine
	}
}

// FieldChange has the line of the field in the file as it is after, or none when it was taken out.
type FieldChange struct {
	Name   string
	Before string
	Line   int
}

// FieldsChanged answers also the title, as one more field, and nothing for a file whose fields cannot be read. How a value
// is written, and what is beside it, are no change.
func FieldsChanged(file string, before, after []byte) []FieldChange {
	was, broken := open(before, nil)
	is, brokenAfter := open(after, nil)
	if broken != nil || brokenAfter != nil {
		return nil
	}
	var changes []FieldChange
	for _, d := range []document{was, is} {
		for n := 0; n < len(d.fields.Content); n += 2 {
			name := d.fields.Content[n].Value
			old, now := was.valueOf(name), is.valueOf(name)
			if sameValue(old, now) || slices.ContainsFunc(changes, func(c FieldChange) bool { return c.Name == name }) {
				continue
			}
			change := FieldChange{Name: name, Before: old.Value}
			if at := is.find(name); at >= 0 {
				change.Line = is.fields.Content[at].Line + 1
			}
			changes = append(changes, change)
		}
	}
	if old := was.title(); schemaOf(file).isTitled && old != is.title() {
		change := FieldChange{Name: "title", Before: old}
		if line, isTitle := is.titleAt(); isTitle {
			change.Line = line + 1
		}
		changes = append(changes, change)
	}
	return changes
}

// A field with no value is as one that is not there.
func (d *document) valueOf(name string) yaml.Node {
	if n := d.find(name); n >= 0 && d.fields.Content[n+1].Tag != "!!null" {
		return *d.fields.Content[n+1]
	}
	return yaml.Node{}
}

func sameValue(a, b yaml.Node) bool {
	return a.Kind == b.Kind && a.Value == b.Value && slices.EqualFunc(a.Content, b.Content, func(a, b *yaml.Node) bool { return sameValue(*a, *b) })
}
