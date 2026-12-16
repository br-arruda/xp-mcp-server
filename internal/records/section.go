package records

import (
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

func (b openBlock) problem() Problem {
	return Problem{Line: b.line + 1, Text: "the " + b.what + " that opens on this line never closes, and takes in every section after it; close it"}
}

func (d document) sections() ([]section, *openBlock) {
	return sectionsIn(d.lines, d.closing+1)
}

// A heading is added at the end of the text: when it is not read back, the last block is open.
func sectionsIn(lines []string, first int) ([]section, *openBlock) {
	body := strings.Join(lines[first:], "")
	source := []byte(body + "\n\n## end\n")
	root := blocks.Parse(text.NewReader(source))
	lineOf := func(node ast.Node) int { return first + strings.Count(body[:min(node.Pos(), len(body))], "\n") }
	var found []section
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		heading, isHeading := node.(*ast.Heading)
		if !isHeading || heading.Level != 2 || heading.Pos() >= len(body) {
			continue
		}
		if len(found) > 0 {
			found[len(found)-1].end = lineOf(node)
		}
		found = append(found, section{name: string(heading.Lines().Value(source)), heading: lineOf(node), end: len(lines)})
	}
	last := root.LastChild()
	if last.Pos() >= len(body) {
		return found, nil
	}
	what := "code fence"
	if last.Kind() == ast.KindHTMLBlock {
		what = "HTML"
	}
	return found, &openBlock{line: lineOf(last), what: what}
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
