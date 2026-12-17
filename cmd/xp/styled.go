package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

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
	return shownWith(out, markdown, func() (string, error) { return backgroundOfTheTerminal(out) })
}

// shownWith is for where the terminal is not asked, as below a form, which reads the terminal itself.
func shownWith(out io.Writer, markdown string, background func() (string, error)) (string, error) {
	markdown = visible(markdown)
	if !isTerminal(out) || os.Getenv("NO_COLOR") != "" {
		return markdown, nil
	}
	width, _, err := term.GetSize(fileOf(out).(*os.File).Fd())
	if err != nil || width < 1 {
		width = 80
	}
	whole, err := styled(markdown, width, background)
	if err != nil {
		return "", err
	}
	// The environment says how many colors there are. Detect would also run, inside tmux, the one that is in the PATH.
	var shown strings.Builder
	_, err = (&colorprofile.Writer{Forward: &shown, Profile: colorprofile.Env(os.Environ())}).WriteString(whole)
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
	// The tables in a list or in a quote.
	nested []grid
	// The lines of the codes, which glamour has only by their places, so that it neither breaks nor changes them.
	code       []string
	background func() (string, error)
}

const margin = 2

func styled(markdown string, width int, background func() (string, error)) (string, error) {
	var asked string
	var refused error
	isAsked := false
	once := func() (string, error) {
		if !isAsked {
			asked, refused = background()
			isAsked = true
		}
		return asked, refused
	}
	// With no width, glamour breaks no line: it would break an address too.
	renderer, err := glamour.NewTermRenderer(glamour.WithStyles(styleOfBothBackgrounds()), glamour.WithWordWrap(0))
	if err != nil {
		return "", err
	}
	s := styling{width: width, glamour: renderer, source: []byte(withItsSymbolsFree(markdown)), background: once}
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
		s.endParagraph(node)
		return ast.WalkContinue, nil
	}
	switch found := node.(type) {
	case *ast.Text:
		s.rewriteText(found)
	case *ast.FencedCodeBlock:
		return ast.WalkContinue, s.placeCode(found.Lines(), string(found.Language(s.source)))
	case *ast.CodeBlock:
		return ast.WalkContinue, s.placeCode(found.Lines(), "")
	case *ast.HTMLBlock:
		s.rewrite(found.Lines(), ofHTML.Replace)
		if found.HasClosure() {
			s.rewrite(segments(found.ClosureLine), ofHTML.Replace)
		}
	case *ast.RawHTML:
		s.rewrite(found.Segments, ofHTML.Replace)
	case *extended.Table:
		return ast.WalkSkipChildren, s.lay(found)
	}
	return ast.WalkContinue, nil
}

const unbreakable = "\u00a0"

// Glamour takes a backslash out of a code, decodes an entity there, leaves out what looks like HTML, as <name>, and keeps
// some of the escapes of a text. A character that it must not touch goes through it as a symbol, which for
// markdown is punctuation too. A text that brings one of these symbols has its code in its place.
const firstUntouched = 0x1D000

func untouched(character byte) string {
	return string(rune(firstUntouched + int(character)))
}

var symbol = regexp.MustCompile(`[\x{1D000}-\x{1D07F}]`)

func withItsSymbolsFree(text string) string {
	return symbol.ReplaceAllStringFunc(text, func(found string) string {
		return fmt.Sprintf("<U+%04X>", []rune(found)[0])
	})
}

var (
	ofCodeSpan = strings.NewReplacer(`\`, untouched('\\'), "&", untouched('&'))
	ofHTML     = strings.NewReplacer("<", untouched('<'), `\`, untouched('\\'), "&", untouched('&'))

	lineGoesOn, lineIsBroken = untouched(' '), untouched('\n')

	escapeEntityOrMark = regexp.MustCompile(escapeOrEntity.String() + `|[&\\]`)
)

// asMeant is a text with its escapes and its entities as a reader of markdown shows them.
func asMeant(given string) string {
	return escapeEntityOrMark.ReplaceAllStringFunc(given, func(found string) string {
		meant := found
		if len(found) == 2 {
			meant = found[1:]
		} else if len(found) > 2 {
			meant = withItsSymbolsFree(visibleInALine(string(util.ResolveEntityNames(util.ResolveNumericReferences([]byte(found))))))
		}
		var kept strings.Builder
		for _, character := range meant {
			if character < utf8.RuneSelf && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", character) {
				kept.WriteString(untouched(byte(character)))
			} else {
				kept.WriteRune(character)
			}
		}
		return kept.String()
	})
}

func (s *styling) rewriteText(found *ast.Text) {
	if found.Parent().Kind() == ast.KindCodeSpan {
		s.rewrite(segments(found.Segment), ofCodeSpan.Replace)
		return
	}
	s.rewrite(segments(found.Segment), asMeant)
	if found.HardLineBreak() {
		s.prose.WriteString(lineIsBroken)
	} else if found.SoftLineBreak() && found.NextSibling() != nil {
		s.prose.WriteString(lineGoesOn)
	}
}

// endParagraph parts the paragraphs of one item of a list, which glamour puts together.
func (s *styling) endParagraph(node ast.Node) {
	isApart := func(one ast.Node) bool {
		return one != nil && (one.Kind() == ast.KindParagraph || one.Kind() == ast.KindTextBlock || one.Kind() == extended.KindTable)
	}
	if !isApart(node) || node.Parent().Kind() != ast.KindListItem || !isApart(node.NextSibling()) {
		return
	}
	if node.Kind() != extended.KindTable {
		end := node.Lines().At(node.Lines().Len() - 1).Stop
		s.prose.Write(s.source[s.taken:end])
		s.taken = end
	}
	s.prose.WriteString(lineIsBroken + lineIsBroken)
}

// codePlace is where a line of a code goes. It is not one of the characters that are restored.
var (
	codePlace   = untouched(0x11)
	placeOfCode = regexp.MustCompile(codePlace + `(\d+)`)
)

func (s *styling) placeCode(lines *text.Segments, language string) error {
	var code strings.Builder
	for _, line := range lines.Sliced(0, lines.Len()) {
		code.Write(line.Value(s.source))
	}
	shown := strings.Split(strings.TrimSuffix(code.String(), "\n"), "\n")
	background, err := s.background()
	if err != nil {
		return err
	}
	if background != "" {
		shown = colored(code.String(), language, background)
	}
	first := len(s.code)
	s.code = append(s.code, shown...)
	s.rewrite(lines, func(string) string {
		first++
		return codePlace + strconv.Itoa(first-1) + "\n"
	})
	return nil
}

func (s *styling) codeInPlace(line string) string {
	lines := strings.Split(line, "\n")
	for n, one := range lines {
		lines[n] = placeOfCode.ReplaceAllStringFunc(one, func(place string) string {
			number, _ := strconv.Atoi(strings.TrimPrefix(place, codePlace))
			return s.code[number]
		})
		if escapes.Strip(lines[n]) != escapes.Strip(one) && strings.TrimSpace(escapes.Strip(lines[n])) == strings.TrimSpace(escapes.Strip(one[:strings.Index(one, codePlace)])) {
			lines[n] = strings.TrimRight(escapes.Strip(lines[n]), " ")
		}
	}
	return strings.Join(lines, "\n")
}

func segments(all ...text.Segment) *text.Segments {
	list := text.NewSegments()
	list.AppendAll(all)
	return list
}

func (s *styling) rewrite(lines *text.Segments, as func(string) string) {
	for _, line := range lines.Sliced(0, lines.Len()) {
		s.prose.Write(s.source[s.taken:line.Start])
		s.prose.WriteString(as(string(s.source[line.Start:line.Stop])))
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
		lines[n] = s.codeInPlace(s.inPlace(wrapped(strings.TrimRight(strings.ReplaceAll(line, lineIsBroken, "\n"), " "), s.width)))
	}
	s.parts = append(s.parts, strings.Trim(strings.Join(lines, "\n"), "\n"))
	return nil
}

func (s *styling) render(prose string) (string, error) {
	// What a link refers to may be in another part.
	for _, one := range s.references {
		for _, label := range []string{string(one.Label()), asMeant(string(one.Label()))} {
			prose = "[" + label + "]: <" + string(one.Destination()) + ">\n\n" + prose
		}
	}
	shown, err := s.glamour.Render(prose)
	if err != nil {
		return "", err
	}
	shown = endOfLine.ReplaceAllStringFunc(shown, func(end string) string {
		sequences := strings.Join(sequence.FindAllString(end, -1), "")
		if strings.HasPrefix(end, lineIsBroken) {
			return lineIsBroken + sequences
		}
		return " " + sequences
	})
	return restored(clickable(shown)), nil
}

// restored has the characters that were untouched, but not yet the ends of the lines.
func restored(shown string) string {
	return strings.Map(func(character rune) rune {
		if character > firstUntouched+' ' && character < firstUntouched+utf8.RuneSelf {
			return character - firstUntouched
		}
		return character
	}, shown)
}

var (
	sequence  = regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	endOfLine = regexp.MustCompile(`[` + lineGoesOn + lineIsBroken + `](?:` + sequence.String() + `| )*(?:\n(?:` + sequence.String() + `|[ │])*)?`)
	link      = regexp.MustCompile(`(\x1b\]8;[^;]*;)([^\a]*)\a([^\a]*)(\x1b\]8;;\a)`)
	ofTheWeb  = regexp.MustCompile(`(?i)^(https?|mailto):`)
)

// clickable leaves to be clicked only the links of the web and of the mail, with no space where the line could be broken.
func clickable(shown string) string {
	return link.ReplaceAllStringFunc(shown, func(whole string) string {
		parts := link.FindStringSubmatch(whole)
		address, seen := parts[2], parts[3]
		if seen == address {
			seen = strings.ReplaceAll(seen, " ", unbreakable)
		}
		if !ofTheWeb.MatchString(address) {
			return seen
		}
		return parts[1] + strings.ReplaceAll(address, " ", "%20") + "\a" + seen + parts[4]
	})
}

// inCell gives to glamour only what has something for it, because a table has many cells.
func (s *styling) inCell(cell string) (string, error) {
	if !strings.ContainsAny(cell, "\\*_~<&[`") && !strings.Contains(cell, "://") {
		return restored(cell), nil
	}
	// After something, no mark is taken as one of the start of a line, such as that of a list.
	const before = "\u2060"
	shown, err := s.render(before + " " + cell)
	return strings.TrimSpace(strings.Replace(shown, before, "", 1)), err
}

var (
	marker      = regexp.MustCompile(`^[ │]*(• |\d+\. |\[[ ✓]\] )?`)
	notOfAQuote = regexp.MustCompile(`[^ │]`)
)

// wrapped goes on below the text of an item or of a quote, and not below its mark.
func wrapped(line string, width int) string {
	below := notOfAQuote.ReplaceAllString(marker.FindString(escapes.Strip(line)), " ")
	lines := brokenAtSpaces(line, width, width-lipgloss.Width(below))
	for n, line := range lines[1:] {
		lines[n+1] = strings.TrimRight(below+line, " ")
	}
	return strings.Join(lines, "\n")
}

// isCopiedWhole is true for an address, a path and a code: glamour puts the unbreakable space around a code.
func isCopiedWhole(word string) bool {
	return strings.ContainsAny(word, "/"+unbreakable) || strings.Contains(word, "mailto:")
}

// brokenAtSpaces leaves an address whole, for the terminal to go on with it in the next row. The first line may have another width than the others.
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
	style.Heading.Color = color("27")
	style.H6.Color = color("29")
	style.LinkText.Color = color("29")
	style.Image.Color = color("162")
	style.HorizontalRule.Color = color("243")
	style.CodeBlock.Color = nil
	style.CodeBlock.Chroma = nil
	return style
}
