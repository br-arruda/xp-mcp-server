package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	escapes "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	extended "github.com/yuin/goldmark/extension/ast"
)

// grid is a table with the style of its cells, but not yet with the place of each one.
type grid struct {
	headers []string
	rows    [][]string
	// The headers as they were written, which name the columns also when the ones shown are short.
	columns []string
}

// lay puts a table of the document apart from the prose, and one in a list or a quote in a place of its own in it, which
// is filled after glamour.
func (s *styling) lay(found *extended.Table) error {
	laid, start, end, err := s.gridOf(found)
	if err != nil {
		return err
	}
	lineStart := strings.LastIndex(string(s.source[:start]), "\n") + 1
	if found.Parent().Kind() != ast.KindDocument {
		marks := strings.TrimSuffix(strings.TrimRight(string(s.source[lineStart:start]), " "), "|")
		s.prose.Write(s.source[s.taken : lineStart+len(marks)])
		if previous := found.PreviousSibling(); previous != nil && (previous.Kind() == ast.KindParagraph || previous.Kind() == ast.KindTextBlock) {
			// A blank line of the container ends the paragraph, which would otherwise go on in the place of the table.
			s.prose.WriteString("\n" + marks)
		}
		s.prose.WriteString(tablePlace + strconv.Itoa(len(s.nested)))
		s.nested = append(s.nested, laid)
		s.taken = end + max(0, strings.Index(string(s.source[end:]), "\n"))
		if !strings.Contains(string(s.source[end:]), "\n") {
			s.taken = len(s.source)
		}
		return nil
	}
	if err := s.endProse(lineStart); err != nil {
		return err
	}
	s.taken = len(s.source)
	if n := strings.Index(string(s.source[end:]), "\n"); n >= 0 {
		s.taken = end + n + 1
	}
	s.parts = append(s.parts, indented(laid.at(s.width-margin)))
	return nil
}

// tablePlace is where a table goes in the prose. It is not one of the characters that are restored.
var tablePlace = untouched(0x10)

func (s *styling) gridOf(found *extended.Table) (laid grid, start, end int, err error) {
	start = len(s.source)
	for line := found.FirstChild(); line != nil; line = line.NextSibling() {
		var cells []string
		for cell := line.FirstChild(); cell != nil; cell = cell.NextSibling() {
			raw := ""
			if cell.Lines().Len() > 0 {
				at := cell.Lines().At(0)
				start, end = min(start, at.Start), max(end, at.Stop)
				inside := styling{source: s.source, taken: at.Start}
				if err := ast.Walk(cell, inside.visit); err != nil {
					return laid, start, end, err
				}
				inside.prose.Write(s.source[inside.taken:at.Stop])
				raw = strings.ReplaceAll(inside.prose.String(), `\|`, "|")
			}
			shown, err := s.inCell(raw)
			if err != nil {
				return laid, start, end, err
			}
			cells = append(cells, shown)
		}
		if line.Kind() == extended.KindTableHeader {
			laid.headers, laid.columns = cells, cells
		} else {
			laid.rows = append(laid.rows, cells)
		}
	}
	return laid, start, end, nil
}

// inPlace has the tables of a line of the prose where glamour left their places.
func (s *styling) inPlace(line string) string {
	if !strings.Contains(line, tablePlace) {
		return line
	}
	lines := strings.Split(line, "\n")
	for n, one := range lines {
		place := placeOfATable.FindStringSubmatchIndex(one)
		if place == nil {
			continue
		}
		before := one[:place[0]]
		number, _ := strconv.Atoi(one[place[2]:place[3]])
		laid := strings.Split(s.nested[number].at(s.width-lipgloss.Width(before)), "\n")
		for m, row := range laid {
			laid[m] = strings.TrimRight(before+"\x1b[m"+row, " ")
			// Below the mark of an item, as below its text.
			before = notOfAQuote.ReplaceAllString(escapes.Strip(before), " ")
		}
		lines[n] = strings.Join(laid, "\n")
	}
	return strings.Join(lines, "\n")
}

var placeOfATable = regexp.MustCompile(tablePlace + `(\d+)`)

func (g grid) at(width int) string {
	const lined, plain = 3, 2
	whole := g
	sizes, fits := g.fit(width, lined)
	between := lined
	if title := slices.Index(g.columns, titleHeader); !fits || title >= 0 && sizes[title] < min(40, g.widest(title)) {
		g = g.shortened()
		if sizes, fits = g.fit(width, lined); !fits {
			between = plain
			sizes, fits = g.fit(width, plain)
		}
	}
	if !fits {
		return whole.inLines(width)
	}
	made := table.New().Headers(g.headers...).BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderColumn(between == lined).BorderStyle(lipgloss.NewStyle().Faint(true)).
		StyleFunc(func(row, column int) lipgloss.Style {
			style := lipgloss.NewStyle()
			if row == table.HeaderRow {
				style = style.Bold(true)
			} else {
				style = styleOf(g.columns[column], g.rows[row][column])
			}
			if column > 0 {
				style = style.PaddingLeft(1)
			}
			if column < len(g.headers)-1 {
				style = style.PaddingRight(1)
			}
			return style
		})
	for _, row := range g.rows {
		cells := make([]string, len(row))
		for n, cell := range row {
			cells[n] = strings.Join(brokenAtSpaces(cell, sizes[n], sizes[n]), "\n")
		}
		made.Row(cells...)
	}
	return strings.TrimRight(made.String(), "\n")
}

func indented(lines string) string {
	var all []string
	for line := range strings.SplitSeq(lines, "\n") {
		all = append(all, strings.TrimRight(strings.Repeat(" ", margin)+line, " "))
	}
	return strings.Join(all, "\n")
}

// The headers of the columns that have a style of their own, or shrink.
const (
	numberHeader   = "NUMBER"
	typeHeader     = "TYPE"
	priorityHeader = "PRIORITY"
	statusHeader   = "STATUS"
	estimateHeader = "ESTIMATE"
	createdHeader  = "CREATED"
	titleHeader    = "TITLE"
	lineHeader     = "LINE"
)

func (g grid) widest(column int) int {
	widest := lipgloss.Width(g.headers[column])
	for _, row := range g.rows {
		widest = max(widest, lipgloss.Width(row[column]))
	}
	return widest
}

// fit answers the widths of the columns. Only the titles shrink, and the lines of a search, or, in a table with none, the widest columns; when they
// would be too narrow to read, or an address would be broken, the table does not fit.
func (g grid) fit(width, between int) (sizes []int, fits bool) {
	least := make([]int, len(g.headers))
	total := between * (len(g.headers) - 1)
	hasTitle := slices.Contains(g.columns, titleHeader)
	for n, header := range g.columns {
		size := g.widest(n)
		sizes, least[n] = append(sizes, size), size
		total += size
		if header == titleHeader || header == lineHeader {
			least[n] = min(size, max(24, g.widestWhole(n)))
		} else if !hasTitle {
			least[n] = min(size, max(12, lipgloss.Width(header), g.widestWhole(n)))
		}
	}
	for ; total > width; total-- {
		widest := -1
		for n, size := range sizes {
			if size > least[n] && (widest < 0 || size > sizes[widest]) {
				widest = n
			}
		}
		if widest < 0 {
			return nil, false
		}
		sizes[widest]--
	}
	return sizes, true
}

func (g grid) widestWhole(column int) (widest int) {
	for _, row := range g.rows {
		for word := range strings.SplitSeq(row[column], " ") {
			if isCopiedWhole(word) {
				widest = max(widest, lipgloss.Width(word))
			}
		}
	}
	return widest
}

var shortHeaders = map[string]string{
	numberHeader: "#", typeHeader: "T", priorityHeader: "PRIO", estimateHeader: "EST", "ITERATION": "IT", "IN PROGRESS": "DOING", "DISCARDED": "DISC", "STATUS BEFORE": "BEFORE",
}

// shortened changes only the headers that are wider than what is below them.
func (g grid) shortened() grid {
	short := grid{headers: slices.Clone(g.headers), rows: g.rows, columns: g.columns}
	for n, header := range g.columns {
		name, hasShort := shortHeaders[header]
		if hasShort && !slices.ContainsFunc(short.rows, func(row []string) bool { return lipgloss.Width(row[n]) >= lipgloss.Width(header) }) {
			short.headers[n] = name
		}
	}
	return short
}

// inLines has each row as "COLUMN: value", for where a table does not fit. The short ones share a line.
func (g grid) inLines(width int) string {
	var all []string
	for _, row := range g.rows {
		var lines []string
		at := 0
		for n, cell := range row {
			if cell == "" || cell == "-" {
				continue
			}
			pair := lipgloss.NewStyle().Faint(true).Render(g.headers[n]+":") + " " + styleOf(g.columns[n], cell).Render(cell)
			size := lipgloss.Width(pair)
			if len(lines) > 0 && at+margin+size <= width {
				lines[len(lines)-1] += strings.Repeat(" ", margin) + pair
				at += margin + size
				continue
			}
			before := strings.Repeat(" ", min(len(lines), 1)*margin)
			pieces := brokenAtSpaces(pair, width-len(before), width-2*margin)
			lines = append(lines, before+strings.Join(pieces, "\n"+strings.Repeat(" ", 2*margin)))
			if at = len(before) + size; len(pieces) > 1 {
				at = width
			}
		}
		all = append(all, strings.Join(lines, "\n"))
	}
	return strings.Join(all, "\n\n")
}

// styleOf gives a color to what a person looks for in the tables of xp. They are the ones of the terminal.
func styleOf(column, cell string) lipgloss.Style {
	style := lipgloss.NewStyle()
	switch column {
	case numberHeader:
		return style.Bold(true)
	case createdHeader:
		return style.Faint(true)
	case typeHeader, priorityHeader, statusHeader:
		switch escapes.Strip(cell) {
		case "insane":
			return style.Foreground(lipgloss.Red).Bold(true)
		case "B", "bug", "high":
			return style.Foreground(lipgloss.Red)
		case "in progress":
			return style.Foreground(lipgloss.Magenta).Bold(true)
		case "ready":
			return style.Foreground(lipgloss.Green)
		case "blocked":
			return style.Foreground(lipgloss.Yellow)
		case "low", "done", "discarded":
			return style.Faint(true)
		case "lowest":
			return style.Faint(true).Italic(true)
		}
	}
	return style
}
