package records

import (
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Only the blocks are parsed, without the headings that are underlined: they do not end a section.
var blocks = parser.NewParser(parser.WithBlockParsers(
	util.Prioritized(parser.NewThematicBreakParser(), 200),
	util.Prioritized(parser.NewListParser(), 300),
	util.Prioritized(parser.NewListItemParser(), 400),
	util.Prioritized(parser.NewCodeBlockParser(), 500),
	util.Prioritized(parser.NewATXHeadingParser(), 600),
	util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
	util.Prioritized(parser.NewBlockquoteParser(), 800),
	util.Prioritized(parser.NewHTMLBlockParser(), 900),
	util.Prioritized(parser.NewParagraphParser(), 1000),
))

var (
	headingLine = regexp.MustCompile(`^ {0,3}##[ \t]`)
	fenceLine   = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})\\s*$")
)

type section struct {
	name    string
	heading int
	end     int
}

// openBlock is a code fence, or HTML such as a comment, that takes in all that comes after it.
type openBlock struct {
	line int
	what string
}

type outline struct {
	sections []section
	open     *openBlock
	// The lines that look like the heading of a section and are not one to the parser, such as one
	// right below HTML. A person takes them for a section, so they are never replaced.
	lookalikes []int
}

func (b openBlock) problem() Problem {
	return Problem{Line: b.line + 1, Text: "the " + b.what + " that opens on this line never closes, and takes in every section after it; close it"}
}

func lookalikeProblem(line int) Problem {
	return Problem{Line: line + 1, Text: "this line looks like the heading of a section and is not read as one; " +
		"put an empty line before it, and no spaces, if it is a section, or put it in a code block if it is not"}
}

func (o outline) problems() []Problem {
	var found []Problem
	if o.open != nil {
		found = append(found, o.open.problem())
	}
	for _, line := range o.lookalikes {
		found = append(found, lookalikeProblem(line))
	}
	return found
}

func (d document) outline() outline {
	return outlineOf(d.lines, d.closing+1)
}

// A heading is added at the end of the text: when it is not read back, the last block is open.
func outlineOf(lines []string, first int) outline {
	body := strings.Join(lines[first:], "")
	source := []byte(body + "\n\n## end\n")
	root := blocks.Parse(text.NewReader(source))
	lineAt := func(pos int) int { return first + strings.Count(body[:min(pos, len(body))], "\n") }
	var o outline
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		heading, isHeading := node.(*ast.Heading)
		if !isHeading || heading.Level != 2 || heading.Pos() >= len(body) {
			continue
		}
		line := lineAt(heading.Pos())
		if len(o.sections) > 0 {
			o.sections[len(o.sections)-1].end = line
		}
		o.sections = append(o.sections, section{name: string(heading.Lines().Value(source)), heading: line, end: len(lines)})
	}
	readable := len(lines)
	if last := root.LastChild(); last.Pos() < len(body) {
		o.open = &openBlock{line: lineAt(last.Pos()), what: "code fence"}
		if last.Kind() == ast.KindHTMLBlock {
			o.open.what = "HTML"
		}
		readable = o.open.line
	}
	code := linesOfCode(root, lines, lineAt)
	for n := first; n < readable; n++ {
		isSection := slices.ContainsFunc(o.sections, func(s section) bool { return s.heading == n })
		if headingLine.MatchString(lines[n]) && !isSection && !code[n] {
			o.lookalikes = append(o.lookalikes, n)
		}
	}
	return o
}

// Only the fences that close count: the end of an item of a list also ends the fence in it, and
// then a person does not see where the code stops.
func linesOfCode(root ast.Node, lines []string, lineAt func(int) int) map[int]bool {
	ends := map[int]int{}
	var find func(ast.Node)
	find = func(parent ast.Node) {
		for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
			if node.Kind() != ast.KindFencedCodeBlock {
				find(node)
				continue
			}
			opening := lineAt(node.Pos())
			ends[opening] = opening + 1
			if content := node.Lines(); content.Len() > 0 {
				ends[opening] = lineAt(content.At(content.Len()-1).Start) + 1
			}
		}
	}
	find(root)
	code := map[int]bool{}
	for opening, end := range ends {
		if _, opensAnother := ends[end]; opensAnother || end >= len(lines) || !fenceLine.MatchString(lines[end]) {
			continue
		}
		for n := opening + 1; n < end; n++ {
			code[n] = true
		}
	}
	return code
}

// Section is one of those that the text of a record has, with its heading as it is in the file.
type Section struct {
	// The one xp gives to the section that has the heading, or nothing.
	Name    string
	Heading string
	Text    string
}

// Sections answers all the text of a record in its order, starting with what is before any heading, and whether
// the file could be read.
func (p Project) Sections(file string, content []byte) (sections []Section, isRead bool) {
	d, broken := open(content, schemaOf(file).headings(p.Settings.Sections))
	if broken != nil {
		return nil, false
	}
	found := d.outline().sections
	before := len(d.lines)
	if len(found) > 0 {
		before = found[0].heading
	}
	if first, end := withoutEmpty(d.lines, d.textStart(schemaOf(file)), before); first < end {
		sections = append(sections, Section{Text: plainText(strings.Join(d.lines[first:end], ""))})
	}
	for _, s := range found {
		section := Section{Heading: s.name, Text: d.read(s)}
		for name, heading := range p.Settings.Sections {
			if s.isNamed(heading) {
				section.Name = name
			}
		}
		sections = append(sections, section)
	}
	return sections, true
}

// HasRootCause answers whether the findings have the heading of the root cause, of level 3, with something below it.
func (p Project) HasRootCause(findings string) bool {
	source := []byte(findings)
	for node := blocks.Parse(text.NewReader(source)).FirstChild(); node != nil; node = node.NextSibling() {
		heading, isHeading := node.(*ast.Heading)
		if !isHeading || heading.Level != 3 || !strings.EqualFold(string(heading.Lines().Value(source)), p.Settings.Sections[rootCause]) {
			continue
		}
		next, isAnother := heading.NextSibling().(*ast.Heading)
		if heading.NextSibling() != nil && (!isAnother || next.Level > heading.Level) {
			return true
		}
	}
	return false
}

func (s section) isNamed(name string) bool {
	return strings.EqualFold(s.name, name)
}

func (d document) textOf(s section) (first, end int) {
	return withoutEmpty(d.lines, s.heading+1, s.end)
}

// The empty lines around a text are layout, and stay out of it.
func withoutEmpty(lines []string, first, end int) (int, int) {
	for first < end && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	for end > first && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return first, end
}

func withoutEmptyLinesAround(text string) string {
	lines := splitLines(text)
	first, end := withoutEmpty(lines, 0, len(lines))
	return plainText(strings.Join(lines[first:end], ""))
}

func (d document) read(s section) string {
	first, end := d.textOf(s)
	return plainText(strings.Join(d.lines[first:end], ""))
}

func plainText(text string) string {
	return strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}
