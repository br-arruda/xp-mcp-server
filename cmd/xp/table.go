package main

import (
	"slices"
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
}

func (s *styling) lay(found *extended.Table) error {
	start, end := len(s.source), 0
	var laid grid
	for line := found.FirstChild(); line != nil; line = line.NextSibling() {
		var cells []string
		for cell := line.FirstChild(); cell != nil; cell = cell.NextSibling() {
			raw := ""
			if cell.Lines().Len() > 0 {
				at := cell.Lines().At(0)
				start, end = min(start, at.Start), max(end, at.Stop)
				inside := styling{source: s.source, taken: at.Start}
				if err := ast.Walk(cell, inside.visit); err != nil {
					return err
				}
				inside.prose.Write(s.source[inside.taken:at.Stop])
				raw = strings.ReplaceAll(inside.prose.String(), `\|`, "|")
			}
			shown, err := s.inCell(raw)
			if err != nil {
				return err
			}
			cells = append(cells, shown)
		}
		if line.Kind() == extended.KindTableHeader {
			laid.headers = cells
		} else {
			laid.rows = append(laid.rows, cells)
		}
	}
	if err := s.endProse(strings.LastIndex(string(s.source[:start]), "\n") + 1); err != nil {
		return err
	}
	s.taken = len(s.source)
	if n := strings.Index(string(s.source[end:]), "\n"); n >= 0 {
		s.taken = end + n + 1
	}
	s.parts = append(s.parts, laid.at(s.width-margin))
	return nil
}

func (g grid) at(width int) string {
	const lined, plain = 3, 2
	whole := g
	sizes, fits := g.fit(width, lined)
	between := lined
	if title := slices.Index(g.headers, titleHeader); !fits || title >= 0 && sizes[title] < min(40, g.widest(title)) {
		g = g.shortened()
		if sizes, fits = g.fit(width, lined); !fits {
			between = plain
			sizes, fits = g.fit(width, plain)
		}
	}
	if !fits {
		return indented(whole.inLines(width))
	}
	made := table.New().Headers(g.headers...).BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderColumn(between == lined).BorderStyle(lipgloss.NewStyle().Faint(true)).
		StyleFunc(func(row, column int) lipgloss.Style {
			style := lipgloss.NewStyle()
			if row == table.HeaderRow {
				style = style.Bold(true)
			} else {
				style = styleOf(g.headers[column], g.rows[row][column])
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
	return indented(made.String())
}

func indented(lines string) string {
	var all []string
	for line := range strings.SplitSeq(lines, "\n") {
		all = append(all, strings.TrimRight(strings.Repeat(" ", margin)+line, " "))
	}
	return strings.Join(all, "\n")
}

const titleHeader = "TITLE"

func (g grid) widest(column int) int {
	widest := lipgloss.Width(g.headers[column])
	for _, row := range g.rows {
		widest = max(widest, lipgloss.Width(row[column]))
	}
	return widest
}

// fit answers the widths of the columns. Only the titles shrink, or, in a table with none, the widest columns; when they
// would be too narrow to read, or an address would be broken, the table does not fit.
func (g grid) fit(width, between int) (sizes []int, fits bool) {
	least := make([]int, len(g.headers))
	total := between * (len(g.headers) - 1)
	hasTitle := slices.Contains(g.headers, titleHeader)
	for n, header := range g.headers {
		size := g.widest(n)
		sizes, least[n] = append(sizes, size), size
		total += size
		if header == titleHeader {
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
	"NUMBER": "#", "TYPE": "T", "PRIORITY": "PRIO", "ESTIMATE": "EST", "ITERATION": "IT", "IN PROGRESS": "DOING", "DISCARDED": "DISC", "STATUS BEFORE": "BEFORE",
}

// shortened changes only the headers that are wider than what is below them.
func (g grid) shortened() grid {
	short := grid{headers: slices.Clone(g.headers)}
	for _, row := range g.rows {
		row = slices.Clone(row)
		for n, header := range g.headers {
			if header == "ESTIMATE" {
				row[n] = strings.TrimSuffix(strings.TrimSuffix(row[n], " points"), " point")
			}
		}
		short.rows = append(short.rows, row)
	}
	for n, header := range g.headers {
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
			pair := lipgloss.NewStyle().Faint(true).Render(g.headers[n]+":") + " " + styleOf(g.headers[n], cell).Render(cell)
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
func styleOf(header, cell string) lipgloss.Style {
	style := lipgloss.NewStyle()
	switch header {
	case "NUMBER", "#":
		return style.Bold(true)
	case "CREATED":
		return style.Faint(true)
	case "TYPE", "T", "PRIORITY", "PRIO", "STATUS":
		switch escapes.Strip(cell) {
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
		}
	}
	return style
}
