package records

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

const (
	mark          = "---"
	byteOrderMark = "\ufeff"
)

// YAML ends a line at them and nothing else does, so its lines would not be the ones of the file.
const hiddenBreaks = "\r\u0085\u2028\u2029"

// The line of a node of the fields is also the index of its line in the file, because the fields
// start on the second one.
type document struct {
	lines   []string
	closing int
	fields  *yaml.Node
}

func open(content []byte, headings []string) (document, *Problem) {
	d := document{lines: splitLines(string(content))}
	if strings.HasPrefix(string(content), byteOrderMark) {
		return d, &Problem{Line: 1, Text: "the file starts with a hidden character, the byte order mark U+FEFF; save it as UTF-8 without it"}
	}
	if !utf8.Valid(content) {
		line := slices.IndexFunc(d.lines, func(line string) bool { return !utf8.ValidString(line) })
		return d, &Problem{Line: line + 1, Text: "this line has bytes that are not UTF-8 text; save the file as UTF-8"}
	}
	if len(d.lines) == 0 || !isMark(d.lines[0]) {
		return d, &Problem{Line: 1, Text: "the file must start with a line ---, followed by its fields and by another line ---"}
	}
	d.closing = 1 + slices.IndexFunc(d.lines[1:], isMark)
	if d.closing == 0 {
		return d, &Problem{Line: 1, Text: "the line --- that opens the fields has no closing line ---; write one after the last field"}
	}
	for _, s := range outlineOf(d.lines[:d.closing], 1).sections {
		if slices.ContainsFunc(headings, s.isNamed) {
			return d, &Problem{Line: s.heading + 1, Text: "the closing line --- is missing before this heading; write it after the last field"}
		}
	}
	for n, line := range d.lines[1:d.closing] {
		if at := strings.IndexAny(strings.TrimSuffix(line, lineEnd(line)), hiddenBreaks); at >= 0 {
			hidden, _ := utf8.DecodeRuneInString(line[at:])
			return d, &Problem{Line: n + 2, Text: fmt.Sprintf("this line has a hidden character, %U, that YAML takes for the end of a line; remove it", hidden)}
		}
	}
	var broken *Problem
	d.fields, broken = parseFields(strings.Join(d.lines[1:d.closing], ""))
	return d, broken
}

// Body answers all that is below the title, or below the fields where there is none, byte by byte.
func (p Project) Body(file string, content []byte) (string, error) {
	d, broken := open(content, schemaOf(file).headings(p.Settings.Sections))
	if broken != nil {
		broken.Path = file
		return "", *broken
	}
	return strings.Join(d.lines[d.textStart(schemaOf(file)):], ""), nil
}

func parseFields(top string) (*yaml.Node, *Problem) {
	loader, err := yaml.NewLoader(strings.NewReader(top))
	if err != nil {
		return nil, &Problem{Text: err.Error()}
	}
	var root yaml.Node
	if err := loader.Load(&root); errors.Is(err, io.EOF) {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	} else if err != nil {
		return nil, notYAML(err)
	}
	if err := loader.Load(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return nil, &Problem{Text: "the fields hold more than one YAML document; remove the line that starts with ... or ---"}
	}
	fields := root.Content[0]
	if fields.Kind != yaml.MappingNode {
		return nil, &Problem{Line: fields.Line + 1, Text: "the fields must be written one on each line, as name: value"}
	}
	for n := 0; n < len(fields.Content); n += 2 {
		if key := fields.Content[n]; key.Column != 1 {
			return nil, &Problem{Line: key.Line + 1, Text: fmt.Sprintf("write the field %q at the start of its own line, as name: value", key.Value)}
		}
	}
	return fields, nil
}

func notYAML(err error) *Problem {
	var where *yaml.LoadError
	if !errors.As(err, &where) {
		return &Problem{Text: "the fields are not valid YAML: " + err.Error()}
	}
	at := where.Mark
	if where.Stage == yaml.ScannerStage && where.ContextMsg != "" {
		at = where.ContextMark
	}
	if at.Line == 0 {
		return &Problem{Text: "the fields are not valid YAML: " + where.Message + "; remove that character"}
	}
	return &Problem{Line: at.Line + 1, Text: "this line is not valid YAML (" + where.Message +
		"); a text with a colon, a quote or another mark goes between quotes, and spaces, not tabs, go before a line"}
}

func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	return lines[:len(lines)-1+min(1, len(lines[len(lines)-1]))]
}

func isMark(line string) bool {
	return strings.TrimRight(line, " \t\r\n") == mark
}

// ReadsTheSame tells whether another text of a file gives the same fields and the same sections, whatever it changed in
// how they are written. The place of every heading counts, because one more would end the section before it.
func (p Project) ReadsTheSame(file string, before, after []byte) bool {
	headings := schemaOf(file).headings(p.Settings.Sections)
	was, broken := open(before, headings)
	is, brokenAfter := open(after, headings)
	if broken != nil || brokenAfter != nil || len(FieldsChanged(file, before, after)) > 0 {
		return false
	}
	read := func(s section) int { return slices.IndexFunc(headings, s.isNamed) }
	old, now := was.outline(), is.outline()
	return len(old.problems()) == len(now.problems()) &&
		slices.EqualFunc(old.sections, now.sections, func(a, b section) bool { return read(a) == read(b) })
}
