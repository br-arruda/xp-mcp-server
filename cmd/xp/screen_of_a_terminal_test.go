package main_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// screen is what a person sees of what a terminal was sent: its lines, with the ones that rolled away at the top, and
// each stretch with its style and its link written in one way, however the program wrote them, or the console that
// paints again what the program wrote.
type screen struct {
	columns, rows int
	above, shown  []row
	// Where the next character goes. At the edge, it goes to the next row, which then continues this one.
	row, column int
	atTheEdge   bool
	saved       [2]int
	// The rows that roll when a line is fed at the last of them.
	top, bottom int
	style       style
	link        string
	printed     string
	parser      *ansi.Parser
	// answer types what a terminal answers when it is asked what it is or where its cursor is. With none, as at a
	// terminal that passes on what the program wrote, the question stays where the test reads it.
	answer func(string)
}

type row struct {
	cells []cell
	// The screen broke a line before this row, and both are one line.
	continues bool
}

type cell struct {
	text, style, link string
	// The second column of a wide character has nothing of its own to show.
	ofTheOneBefore bool
}

func newScreen(columns, rows int) *screen {
	s := &screen{columns: columns, rows: rows, shown: make([]row, rows), bottom: rows - 1, parser: ansi.NewParser()}
	s.parser.SetHandler(ansi.Handler{Print: s.print, Execute: s.execute, HandleCsi: s.control, HandleEsc: s.escape, HandleOsc: s.command})
	return s
}

func (s *screen) Write(sent []byte) (int, error) {
	s.parser.Parse(sent)
	return len(sent), nil
}

func (s *screen) print(r rune) {
	text, width := string(r), 1
	if r > '~' {
		width = ansi.StringWidth(text)
	}
	if width == 0 {
		if s.column > 0 && s.column <= len(s.shown[s.row].cells) {
			s.shown[s.row].cells[s.column-1].text += text
		}
		return
	}
	if s.atTheEdge || s.column+width > s.columns {
		s.column = 0
		s.feed()
		s.shown[s.row].continues = true
	}
	s.put(text, width)
	s.printed = text
}

func (s *screen) put(text string, width int) {
	line := &s.shown[s.row]
	for len(line.cells) < s.column+width {
		line.cells = append(line.cells, cell{})
	}
	style := s.style.String()
	line.cells[s.column] = cell{text: text, style: style, link: s.link}
	for n := 1; n < width; n++ {
		line.cells[s.column+n] = cell{style: style, link: s.link, ofTheOneBefore: true}
	}
	s.column += width
	if s.column >= s.columns {
		s.column, s.atTheEdge = s.columns-1, true
	}
}

func (s *screen) execute(control byte) {
	switch control {
	case '\r':
		s.moveTo(s.row, 0)
	case '\n', '\v', '\f':
		s.feed()
	case '\b':
		s.moveTo(s.row, s.column-1)
	case '\t':
		s.moveTo(s.row, (s.column/8+1)*8)
	}
}

func (s *screen) moveTo(row, column int) {
	s.row, s.column, s.atTheEdge = min(max(row, 0), s.rows-1), min(max(column, 0), s.columns-1), false
}

// feed goes one row down, and at the last row that rolls, the rows roll: the first of the screen is kept above it.
func (s *screen) feed() {
	s.atTheEdge = false
	if s.row != s.bottom {
		s.row = min(s.row+1, s.rows-1)
		return
	}
	s.roll(s.top, 1, false)
}

// roll takes rows out at a row of the region that rolls, with as many empty ones at its end; a negative number puts
// empty rows in there, and the last ones go. A row that leaves the screen at its top, and was not deleted, is kept.
func (s *screen) roll(at, rows int, deleted bool) {
	if at < s.top || at > s.bottom {
		return
	}
	region := s.shown[at : s.bottom+1]
	for ; rows > 0; rows-- {
		if at == 0 && !deleted {
			s.above = append(s.above, region[0])
		}
		copy(region, region[1:])
		region[len(region)-1] = row{}
	}
	for ; rows < 0; rows++ {
		copy(region[1:], region)
		region[0] = row{}
	}
}

func (s *screen) erase(row, from, to int) {
	cells := s.shown[row].cells
	for n := max(from, 0); n < min(to, len(cells)); n++ {
		cells[n] = cell{}
	}
}

func (s *screen) control(cmd ansi.Cmd, params ansi.Params) {
	first, _, _ := params.Param(0, 0)
	count := max(first, 1)
	if cmd.Prefix() != 0 || cmd.Intermediate() != 0 {
		return
	}
	switch cmd.Final() {
	case 'A':
		s.moveTo(s.row-count, s.column)
	case 'B', 'e':
		s.moveTo(s.row+count, s.column)
	case 'C', 'a':
		s.moveTo(s.row, s.column+count)
	case 'D':
		s.moveTo(s.row, s.column-count)
	case 'E':
		s.moveTo(s.row+count, 0)
	case 'F':
		s.moveTo(s.row-count, 0)
	case 'G', '`':
		s.moveTo(s.row, count-1)
	case 'd':
		s.moveTo(count-1, s.column)
	case 'H', 'f':
		column, _, _ := params.Param(1, 1)
		s.moveTo(count-1, max(column, 1)-1)
	case 'J':
		s.eraseRows(first)
	case 'K':
		s.eraseInRow(first)
	case 'X':
		s.erase(s.row, s.column, s.column+count)
	case 'P':
		s.shift(-count)
	case '@':
		s.shift(count)
	case 'L':
		s.roll(s.row, -count, true)
	case 'M':
		s.roll(s.row, count, true)
	case 'S':
		s.roll(s.top, count, false)
	case 'T':
		s.roll(s.top, -count, false)
	case 'b':
		for ; count > 0; count-- {
			for _, again := range s.printed {
				s.print(again)
			}
		}
	case 'r':
		bottom, _, _ := params.Param(1, s.rows)
		if top := count - 1; top < min(max(bottom, 1), s.rows)-1 {
			s.top, s.bottom = top, min(max(bottom, 1), s.rows)-1
			s.moveTo(0, 0)
		}
	case 'm':
		s.style = s.style.after(params)
	case 'c':
		if first == 0 && s.answer != nil {
			s.answer("\x1b[?61c")
		}
	case 'n':
		if first == 6 && s.answer != nil {
			s.answer(fmt.Sprintf("\x1b[%d;%dR", s.row+1, s.column+1))
		}
	}
}

func (s *screen) eraseRows(which int) {
	from, to := 0, s.rows
	switch which {
	case 0:
		from = s.row + 1
		s.erase(s.row, s.column, s.columns)
	case 1:
		to = s.row
		s.erase(s.row, 0, s.column+1)
	case 2:
	default:
		return
	}
	for n := from; n < to; n++ {
		s.shown[n] = row{}
	}
}

func (s *screen) eraseInRow(which int) {
	switch which {
	case 0:
		s.erase(s.row, s.column, s.columns)
	case 1:
		s.erase(s.row, 0, s.column+1)
	case 2:
		s.erase(s.row, 0, s.columns)
	}
}

// shift takes cells out at the cursor, or with a positive number puts empty ones in there.
func (s *screen) shift(cells int) {
	line := &s.shown[s.row]
	if s.column >= len(line.cells) {
		return
	}
	if cells < 0 {
		line.cells = append(line.cells[:s.column], line.cells[min(s.column-cells, len(line.cells)):]...)
		return
	}
	line.cells = append(line.cells[:s.column], append(make([]cell, cells), line.cells[s.column:]...)...)
	line.cells = line.cells[:min(len(line.cells), s.columns)]
}

func (s *screen) escape(cmd ansi.Cmd) {
	if cmd.Intermediate() != 0 {
		return
	}
	switch cmd.Final() {
	case '7':
		s.saved = [2]int{s.row, s.column}
	case '8':
		s.moveTo(s.saved[0], s.saved[1])
	case 'D':
		s.feed()
	case 'E':
		s.column = 0
		s.feed()
	case 'M':
		s.atTheEdge = false
		if s.row != s.top {
			s.row = max(s.row-1, 0)
			return
		}
		s.roll(s.top, -1, false)
	}
}

func (s *screen) command(number int, data []byte) {
	if parts := strings.SplitN(string(data), ";", 3); number == 8 && len(parts) == 3 {
		s.link = parts[2]
	}
}

// style is how the next characters are shown.
type style struct {
	foreground, background string
	on                     [10]bool
}

// The attributes are written each in a sequence of its own, the colors first and the bold last, so that a text is found
// after the attribute that the program gave it last, as where nothing is between the program and who reads.
var attributes = []int{2, 3, 4, 5, 7, 8, 9, 1}

func (s style) String() string {
	var text strings.Builder
	for _, color := range []string{s.foreground, s.background} {
		if color != "" {
			text.WriteString("\x1b[" + color + "m")
		}
	}
	for _, attribute := range attributes {
		if s.on[attribute] {
			text.WriteString("\x1b[" + strconv.Itoa(attribute) + "m")
		}
	}
	return text.String()
}

func (s style) after(params ansi.Params) style {
	if len(params) == 0 {
		return style{}
	}
	off := map[int][]int{22: {1, 2}, 23: {3}, 24: {4}, 25: {5}, 27: {7}, 28: {8}, 29: {9}}
	for n := 0; n < len(params); n++ {
		switch code := params[n].Param(0); {
		case code == 0:
			s = style{}
		case code == 4 && params[n].HasMore():
			n++
			s.on[4] = params[n].Param(1) != 0
		case code == 6 || code == 21:
			s.on[map[int]int{6: 5, 21: 4}[code]] = true
		case code >= 1 && code <= 9:
			s.on[code] = true
		case off[code] != nil:
			for _, attribute := range off[code] {
				s.on[attribute] = false
			}
		case code >= 30 && code <= 37 || code >= 90 && code <= 97:
			s.foreground = strconv.Itoa(code)
		case code >= 40 && code <= 47 || code >= 100 && code <= 107:
			s.background = strconv.Itoa(code)
		case code == 39:
			s.foreground = ""
		case code == 49:
			s.background = ""
		case code == 38:
			s.foreground, n = colorAt(params, n)
		case code == 48:
			s.background, n = colorAt(params, n)
		case code == 58:
			_, n = colorAt(params, n)
		}
	}
	return s
}

// colorAt answers a color of 256 or of red, green and blue, written with semicolons, and the parameter where it ends.
// With colons, the three may come after the name of a color space, which is left out.
func colorAt(params ansi.Params, at int) (color string, end int) {
	values := []string{strconv.Itoa(params[at].Param(0))}
	withColons := params[at].HasMore()
	end = at
	for end+1 < len(params) && (withColons && params[end].HasMore() || !withColons && len(values) < 5) {
		end++
		values = append(values, strconv.Itoa(params[end].Param(0)))
		if !withColons && len(values) == 3 && values[1] == "5" {
			break
		}
	}
	switch {
	case len(values) >= 3 && values[1] == "5":
		return strings.Join(values[:3], ";"), end
	case len(values) == 6 && values[1] == "2":
		return strings.Join(append(values[:2:2], values[3:]...), ";"), end
	case len(values) == 5 && values[1] == "2":
		return strings.Join(values, ";"), end
	}
	return "", end
}

// text answers the lines from the first that was sent to the one of the cursor, or to the last that shows something.
// Each ends with a line end but the last, so a text that ended with one ends with one here.
func (s *screen) text() string {
	var lines [][]cell
	last, cursor := 0, 0
	for n, row := range append(append([]row{}, s.above...), s.shown...) {
		if row.continues && len(lines) > 0 {
			whole := slices.Clone(lines[len(lines)-1])
			for len(whole) < s.columns {
				whole = append(whole, cell{})
			}
			lines[len(lines)-1] = append(whole, row.cells...)
		} else {
			lines = append(lines, row.cells)
		}
		if n == len(s.above)+s.row {
			cursor = len(lines) - 1
		}
		if len(visible(lines[len(lines)-1])) > 0 {
			last = len(lines) - 1
		}
	}
	var text strings.Builder
	for n, line := range lines[:max(last, cursor)+1] {
		if n > 0 {
			text.WriteByte('\n')
		}
		writeLine(&text, visible(line))
	}
	return text.String()
}

// visible leaves out the spaces that end a line with no style: nobody sees them, and a console sends them or not.
func visible(line []cell) []cell {
	for len(line) > 0 {
		if last := line[len(line)-1]; strings.TrimSpace(last.text) != "" || last.style != "" || last.link != "" {
			break
		}
		line = line[:len(line)-1]
	}
	return line
}

func writeLine(text *strings.Builder, line []cell) {
	style, link := "", ""
	change := func(toStyle, toLink string) {
		if toLink != link && link != "" {
			text.WriteString("\x1b]8;;\x1b\\")
		}
		if toStyle != style {
			if style != "" {
				text.WriteString("\x1b[m")
			}
			text.WriteString(toStyle)
		}
		if toLink != link && toLink != "" {
			text.WriteString("\x1b]8;;" + toLink + "\x1b\\")
		}
		style, link = toStyle, toLink
	}
	for _, cell := range line {
		change(cell.style, cell.link)
		switch {
		case cell.ofTheOneBefore:
		case cell.text == "":
			text.WriteByte(' ')
		default:
			text.WriteString(cell.text)
		}
	}
	change("", "")
}
