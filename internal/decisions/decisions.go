// Package decisions checks the form of the decisions of a project, its ADRs, by the table that one of them has.
package decisions

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/yuin/goldmark/ast"
)

const (
	number = "<NNN>"
	day    = "<YYYY-MM-DD>"
	anyOf  = "<text>"
)

var (
	placeholder = regexp.MustCompile(`<NNN>|<YYYY-MM-DD>|<text>`)
	digits      = regexp.MustCompile(`\d+`)
)

type problem struct {
	line int
	text string
}

type check struct {
	form   Form
	number string
	found  map[int]entry
	// The problems of a file, which are told in the order of its lines.
	problems []problem
}

// Problems answers what to correct in a decision, each with its line first, as in "3: this line is not ...".
func (f Form) Problems(file string, content []byte) []string {
	text := read(content)
	c := check{form: f, number: digits.FindString(filepath.Base(file)), found: map[int]entry{}}
	c.place(text.top(), func(r row) bool { return r.place == atTheTop })
	c.place(text.sections, func(r row) bool { return r.place == isSection })
	c.placeInSections(text)
	c.tellMissing()
	slices.SortStableFunc(c.problems, func(a, b problem) int { return cmp.Compare(a.line, b.line) })
	var told []string
	for _, one := range c.problems {
		told = append(told, fmt.Sprintf("%d: %s", one.line, one.text))
	}
	return told
}

func (c *check) tell(line int, format string, args ...any) {
	c.problems = append(c.problems, problem{line, fmt.Sprintf(format, args...)})
}

func (c *check) place(entries []entry, ofThese func(row) bool) {
	last, isAfterOneLeftOver := -1, false
	for _, one := range entries {
		n := slices.IndexFunc(c.form.rows, func(r row) bool { return ofThese(r) && r.begins(one.text) })
		if n < 0 {
			c.tellLeftOver(one, isAfterOneLeftOver)
			isAfterOneLeftOver = true
			continue
		}
		isAfterOneLeftOver = false
		if n < last && !c.has(n) {
			c.tell(one.line, "`%s` comes after `%s`; put it before", c.form.rows[n].text, c.form.rows[last].text)
		}
		last = max(last, n)
		c.take(n, one)
	}
}

func (c *check) tellLeftOver(one entry, isAfterAnother bool) {
	switch {
	case one.isHeading:
		c.tell(one.line, "the section `%s` is not in the form; take it out, or make it one of level 3 inside another", one.text)
	case !isAfterAnother:
		c.tell(one.line, "what starts here is not in the form; take it out, or put it in one of the sections")
	}
}

func (c *check) has(n int) bool {
	_, has := c.found[n]
	return has
}

func (c *check) take(n int, one entry) {
	r := c.form.rows[n]
	if c.has(n) {
		c.tell(one.line, "`%s` is there more than once; keep one", r.text)
		return
	}
	c.found[n] = one
	hasNumber := strings.Contains(r.text, number)
	switch {
	case hasNumber && c.number == "":
		c.tell(one.line, "the name of the file has no number, which `%s` asks for; give it one", r.text)
	case r.accepts(one.text, c.number):
	case hasNumber:
		c.tell(one.line, "this line is not `%s`, where `%s` is %s, as in the name of the file; correct it", r.text, number, c.number)
	default:
		c.tell(one.line, "this line is not `%s`; correct it", r.text)
	}
}

func (c *check) placeInSections(text document) {
	for n, r := range c.form.rows {
		section, isThere := c.found[r.section]
		if r.place != inASection || !isThere {
			continue
		}
		for _, line := range text.linesOf(section) {
			if r.begins(line.text) {
				c.take(n, line)
			}
		}
	}
}

func (c *check) tellMissing() {
	for n, r := range c.form.rows {
		sayer, isSaid := c.found[r.sayer]
		says := r.when == whenSaid && isSaid && strings.Contains(sayer.text, r.word)
		switch one, isThere := c.found[n]; {
		case isThere && r.when == whenSaid && isSaid && !says:
			c.tell(one.line, "`%s` is there, and `%s` does not say `%s`; say it there, or take this out", r.text, c.form.rows[r.sayer].text, r.word)
		case isThere || r.when != always && !says:
		case r.place == inASection:
			if section, isThere := c.found[r.section]; isThere {
				c.tell(section.line, "there is no `%s` in this section; write it, in a line of its own", r.text)
			}
		case says:
			c.tell(sayer.line, "this line says `%s`, and there is no `%s`; write it %s, or correct this line", r.word, r.text, c.placeOf(n))
		default:
			c.tell(c.lineBefore(n), "there is no `%s`; write it %s", r.text, c.placeOf(n))
		}
	}
}

// before answers the closest row before n that the file has, or none.
func (c *check) before(n int) int {
	for n--; n >= 0; n-- {
		if c.has(n) && c.form.rows[n].place != inASection {
			break
		}
	}
	return n
}

func (c *check) lineBefore(n int) int {
	return max(c.found[c.before(n)].line, 1)
}

func (c *check) placeOf(n int) string {
	if n = c.before(n); n >= 0 {
		return "below `" + c.form.rows[n].text + "`"
	}
	return "at the top"
}

// begins is whether the line is the one of the row, right or wrong.
func (r row) begins(line string) bool {
	at := placeholder.FindStringIndex(r.text)
	if at == nil {
		return line == r.text
	}
	return strings.HasPrefix(line, strings.TrimSpace(r.text[:at[0]]))
}

func (r row) accepts(line, numberOfFile string) bool {
	var pattern strings.Builder
	end := 0
	for _, at := range placeholder.FindAllStringIndex(r.text, -1) {
		pattern.WriteString(regexp.QuoteMeta(r.text[end:at[0]]))
		switch r.text[at[0]:at[1]] {
		case number:
			pattern.WriteString(numberOfFile)
		case day:
			pattern.WriteString(`(\d{4}-\d{2}-\d{2})`)
		case anyOf:
			pattern.WriteString(`\S(?:.*\S)?`)
		}
		end = at[1]
	}
	found := regexp.MustCompile("^" + pattern.String() + regexp.QuoteMeta(r.text[end:]) + "$").FindStringSubmatch(line)
	return found != nil && !slices.ContainsFunc(found[1:], isNoDay)
}

func isNoDay(text string) bool {
	_, err := time.Parse(time.DateOnly, text)
	return err != nil
}

type entry struct {
	line      int
	text      string
	isHeading bool
}

// document has the sections of level 2, and one of level 1 only after the first of them: the title comes before.
type document struct {
	lines    []string
	sections []entry
	// The lines of a code or of HTML, which show a form and do not have it.
	quoted map[int]bool
}

func read(content []byte) document {
	source := withLF(content)
	text := document{lines: strings.Split(string(source), "\n"), quoted: map[int]bool{}}
	for node := parse(source).FirstChild(); node != nil; node = node.NextSibling() {
		switch block := node.(type) {
		case *ast.Heading:
			if block.Level == 2 || block.Level == 1 && len(text.sections) > 0 {
				title := strings.Repeat("#", block.Level) + " " + string(block.Lines().Value(source))
				text.sections = append(text.sections, entry{lineAt(source, block.Pos()), strings.TrimSpace(title), true})
			}
		case *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
			for _, segment := range block.Lines().Sliced(0, block.Lines().Len()) {
				text.quoted[lineAt(source, segment.Start)] = true
			}
		}
	}
	return text
}

func (d document) top() []entry {
	end := len(d.lines) + 1
	if len(d.sections) > 0 {
		end = d.sections[0].line
	}
	return d.between(1, end)
}

func (d document) linesOf(section entry) []entry {
	end := len(d.lines) + 1
	for _, other := range d.sections {
		if other.line > section.line {
			end = other.line
			break
		}
	}
	return slices.DeleteFunc(d.between(section.line+1, end), func(one entry) bool { return d.quoted[one.line] })
}

func (d document) between(first, end int) []entry {
	var entries []entry
	for line := first; line < end; line++ {
		if text := strings.TrimSpace(d.lines[line-1]); text != "" {
			entries = append(entries, entry{line: line, text: text})
		}
	}
	return entries
}
