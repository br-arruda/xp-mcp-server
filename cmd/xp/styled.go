package main

import (
	"html"
	"io"
	"os"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	escapes "github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/yuin/goldmark/ast"
	extended "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// shownAt has the style only at a terminal that shows colors to a person who wants them.
func shownAt(out io.Writer, markdown string) (string, error) {
	markdown = visible(markdown)
	if !isTerminal(out) || os.Getenv("NO_COLOR") != "" {
		return markdown, nil
	}
	width, _, err := term.GetSize(out.(*os.File).Fd())
	if err != nil || width < 1 {
		width = 80
	}
	whole, err := styled(markdown, width)
	if err != nil {
		return "", err
	}
	var shown strings.Builder
	_, err = (&colorprofile.Writer{Forward: &shown, Profile: colorprofile.Detect(out, os.Environ())}).WriteString(whole)
	return shown.String(), err
}

// styling lays out the tables of a markdown by itself, and gives the rest to glamour.
type styling struct {
	width      int
	glamour    *glamour.TermRenderer
	source     []byte
	references []parser.Reference
	// What of the source is already in prose, which is the text to be given to glamour.
	taken int
	prose strings.Builder
	parts []string
}

const margin = 2

func styled(markdown string, width int) (string, error) {
	// With no width, glamour breaks no line: it would break an address too.
	renderer, err := glamour.NewTermRenderer(glamour.WithStyles(styleOfBothBackgrounds()), glamour.WithWordWrap(0))
	if err != nil {
		return "", err
	}
	s := styling{width: width, glamour: renderer, source: []byte(withEntitiesVisible(markdown))}
	context := parser.NewContext()
	document := markdownOfGitHub.Parser().Parse(text.NewReader(s.source), parser.WithContext(context))
	s.references = context.References()
	if err := ast.Walk(document, s.visit); err != nil {
		return "", err
	}
	if err := s.endProse(len(s.source)); err != nil {
		return "", err
	}
	return "\n" + strings.ReplaceAll(strings.Join(s.parts, "\n\n"), unbreakable, " ") + "\n\n", nil
}

func (s *styling) visit(node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	switch found := node.(type) {
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		s.rewrite(node.Lines(), ofCode)
	case *ast.HTMLBlock:
		s.rewrite(found.Lines(), ofHTML)
		if found.HasClosure() {
			s.rewrite(segments(found.ClosureLine), ofHTML)
		}
	case *ast.RawHTML:
		s.rewrite(found.Segments, ofHTML)
	case *extended.Table:
		if found.Parent().Kind() != ast.KindDocument {
			break
		}
		return ast.WalkSkipChildren, s.lay(found)
	}
	return ast.WalkContinue, nil
}

const unbreakable = "\u00a0"

var (
	// The lines of a code are not broken, and glamour takes a backslash out of them.
	ofCode = strings.NewReplacer(" ", unbreakable, `\`, `\\`)
	// What looks like HTML, as <name>, glamour leaves out.
	ofHTML = strings.NewReplacer("<", `\<`)
)

func segments(all ...text.Segment) *text.Segments {
	list := text.NewSegments()
	list.AppendAll(all)
	return list
}

func (s *styling) rewrite(lines *text.Segments, as *strings.Replacer) {
	for _, line := range lines.Sliced(0, lines.Len()) {
		s.prose.Write(s.source[s.taken:line.Start])
		s.prose.WriteString(as.Replace(string(s.source[line.Start:line.Stop])))
		s.taken = line.Stop
	}
}

func (s *styling) endProse(at int) error {
	s.prose.Write(s.source[s.taken:at])
	s.taken = at
	prose := s.prose.String()
	s.prose.Reset()
	if strings.TrimSpace(prose) == "" {
		return nil
	}
	shown, err := s.render(prose)
	if err != nil {
		return err
	}
	lines := strings.Split(shown, "\n")
	for n, line := range lines {
		lines[n] = wrapped(strings.TrimRight(line, " "), s.width)
	}
	s.parts = append(s.parts, strings.Trim(strings.Join(lines, "\n"), "\n"))
	return nil
}

func (s *styling) render(prose string) (string, error) {
	// What a link refers to may be in another part.
	for _, one := range s.references {
		prose = "[" + string(one.Label()) + "]: <" + string(one.Destination()) + ">\n\n" + prose
	}
	return s.glamour.Render(prose)
}

// inCell gives to glamour only what has something for it, because a table has many cells.
func (s *styling) inCell(cell string) (string, error) {
	if !strings.ContainsAny(cell, "\\*_~<&[`") && !strings.Contains(cell, "://") {
		return cell, nil
	}
	// After something, no mark is taken as one of the start of a line, such as that of a list.
	const before = "\u2060"
	shown, err := s.render(before + " " + cell)
	return strings.TrimSpace(strings.Replace(shown, before, "", 1)), err
}

var entity = regexp.MustCompile(`&#?\w+;?`)

// withEntitiesVisible finds the ones that markdown, or glamour, would turn into what a terminal obeys.
func withEntitiesVisible(markdown string) string {
	return entity.ReplaceAllStringFunc(markdown, func(found string) string {
		for _, meant := range []string{html.UnescapeString(found), string(util.ResolveNumericReferences([]byte(found)))} {
			if shown := visible(meant); shown != meant {
				return shown
			}
		}
		return found
	})
}

var (
	marker      = regexp.MustCompile(`^[ │]*(• |\d+\. |\[[ ✓]\] )?`)
	notOfAQuote = regexp.MustCompile(`[^ │]`)
)

// wrapped goes on below the text of an item or of a quote, and not below its mark.
func wrapped(line string, width int) string {
	below := notOfAQuote.ReplaceAllString(marker.FindString(escapes.Strip(line)), " ")
	lines := brokenAtSpaces(line, width, width-lipgloss.Width(below))
	return strings.Join(lines, "\n"+below)
}

// isCopiedWhole is true for an address, a path and a code: glamour puts the unbreakable space around a code.
func isCopiedWhole(word string) bool {
	return strings.ContainsAny(word, "/"+unbreakable)
}

// brokenAtSpaces leaves an address whole, for the terminal to go
// on with it in the next row. The first line may have another width than the others.
func brokenAtSpaces(line string, first, others int) []string {
	var lines strings.Builder
	at, room, isBlank := 0, first, true
	for n, word := range strings.Split(line, " ") {
		if others > 0 && lipgloss.Width(word) > others && !isCopiedWhole(word) {
			word = escapes.Hardwrap(word, others, true)
		}
		for m, piece := range strings.Split(word, "\n") {
			size := lipgloss.Width(piece)
			switch {
			case m > 0, n > 0 && !isBlank && at+1+size > room:
				lines.WriteString("\n")
				at, room, isBlank = 0, others, true
			case n > 0:
				lines.WriteString(" ")
				at++
			}
			lines.WriteString(piece)
			at += size
			isBlank = isBlank && size == 0
		}
	}
	// Each line ends its style and begins it again, so that what goes between two of them has none.
	var whole strings.Builder
	writer := lipgloss.NewWrapWriter(&whole)
	_, _ = writer.Write([]byte(lines.String()))
	_ = writer.Close()
	return strings.Split(whole.String(), "\n")
}

// styleOfBothBackgrounds is the dark one of glamour with the colors that are also read on a light background, so that the
// terminal is not asked for its own, which some answer late or never.
func styleOfBothBackgrounds() ansi.StyleConfig {
	color := func(number string) *string { return &number }
	style := styles.DarkStyleConfig
	style.Document.Color = nil
	style.Heading.Color = color("33")
	style.H6.Color = color("29")
	style.LinkText.Color = color("29")
	style.Image.Color = color("162")
	style.HorizontalRule.Color = color("243")
	style.CodeBlock.Color = nil
	style.CodeBlock.Chroma = nil
	return style
}
