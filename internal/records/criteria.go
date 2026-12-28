package records

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Criterion is an item of a list at the first level of the section of the acceptance criteria; what is nested in it
// is its detail.
type Criterion struct {
	// From 1, in the order of the section.
	Place int
	// Its first paragraph in one line, with neither the box nor the mark of the client.
	Text  string
	IsMet bool
	// Only the client can validate it.
	IsOfClient bool
	// Nothing when the day is not said, or is not one.
	ValidatedOn string

	// The box and the mark of the client are between the two places of the section.
	start, end int
	// What a write puts before the box, in place of the spaces that made its text code.
	before string
	hasBox bool
	// It starts with no paragraph, such as a code fence, and then its box has a line of its own.
	isBlock bool
	// As it is written, or nothing.
	client string
	// A start of the client that is not read as the mark, as it is written.
	odd string
}

// A box is what GitHub reads as one, and then it has a mark or a space inside. An empty one is not, and a box takes its place.
var (
	boxOfCriterion = regexp.MustCompile(`(?i)^\[([ x]?)\](?:[\s\p{Zs}]+|$)`)
	markOfClient   = regexp.MustCompile(`(?i)^\(client(?:, (\d{4}-\d{2}-\d{2}))?\)\s*`)
	// What a person may have meant as the mark, so that it is never taken for a criterion that anybody may tick.
	startOfClient = regexp.MustCompile(`(?i)^[*_]*\(\s*client\s*(?:\)|,[^)\n]*\)?)[*_]*`)
)

// Outside a list GitHub shows no box, so a mark there counts for nothing until the line is a criterion of a list.
var boxWithNoList = regexp.MustCompile(`^ {0,3}(\[[ xX]?\])(?:[\t\f\r\p{Zs}]+|(?m:$))`)

var markerOfItem = regexp.MustCompile(`^ *(?:[-*+]|\d+[.)])`)

// Criteria answers none for a spike.
func (i Item) Criteria() []Criterion {
	section := inAList(i.AcceptanceCriteria)
	found := criteriaOf(section)
	for n := range found {
		found[n].IsMet = found[n].IsMet && section == i.AcceptanceCriteria
	}
	return found
}

// MarkCriteria answers the text of the section with the criteria in these places marked as met, those of the client on
// this day, or as not met. Any other with no box gets one.
func MarkCriteria(section string, met, notMet []int, day string) string {
	section = inAList(section)
	all := criteriaOf(section)
	for _, c := range slices.Backward(all) {
		switch isMet := slices.Contains(met, c.Place); {
		case isMet || slices.Contains(notMet, c.Place):
			c.IsMet = isMet
			if c.IsOfClient {
				c.client = "(client)"
			}
			if c.IsOfClient && isMet && day != "" {
				c.client = "(client, " + day + ")"
			}
		case c.hasBox:
			continue
		}
		beside := section[:c.start] + c.before + c.head(section) + section[c.end:]
		// Beside its box a text that was code goes on in the lines after it, and one under its box may be no heading.
		apart := section[:c.start] + c.before + c.box() + "\n\n" + spacesTo(section[:c.end]) + section[c.end:]
		if !c.isAlone(all, beside) && c.isAlone(all, apart) {
			beside = apart
		}
		section = beside
		all[c.Place-1] = c
	}
	return section
}

// isAlone tells whether the text says of each criterion what it said, but of this one what is written now.
func (c Criterion) isAlone(all []Criterion, section string) bool {
	return slices.EqualFunc(all, criteriaOf(section), func(was, is Criterion) bool {
		if was.Place == c.Place {
			was = c
		}
		return was.Text == is.Text && was.IsMet == is.IsMet && was.client == is.client && was.odd == is.odd && (is.hasBox || was.Place != c.Place)
	})
}

func (c Criterion) box() string {
	head := "[ ]"
	if c.IsMet {
		head = "[x]"
	}
	if c.client != "" {
		head += " " + c.client
	}
	return head
}

func (c Criterion) head(section string) string {
	head := c.box()
	switch {
	case c.end > c.start && !unicode.IsSpace(lastRune(section[:c.end])):
		// Nothing was between it and what comes after.
		return head
	case c.isBlock:
		return head + "\n" + spacesTo(section[:c.start])
	}
	return head + " "
}

// spacesTo answers as many spaces as there are columns before the end of the text, in its line.
func spacesTo(text string) string {
	column := 0
	for _, before := range text[strings.LastIndex(text, "\n")+1:] {
		column++
		if before == '\t' {
			// It goes on to the next column that is a multiple of four.
			column = (column + 3) / 4 * 4
		}
	}
	return strings.Repeat(" ", column)
}

func lastRune(text string) rune {
	last, _ := utf8.DecodeLastRuneInString(text)
	return last
}

// inAList makes one item of a section that has no list, and one of each line in it that starts with a box.
// A text that cannot be the one of a section stays as it is, because inside an item nobody would see why.
func inAList(section string) string {
	o := outlineOf(splitLines(section), 0)
	if strings.TrimSpace(section) == "" || len(o.sections) > 0 || len(o.problems()) > 0 || len(listsIn([]byte(section))) > 0 {
		return section
	}
	lines := splitLines(section)
	for n, line := range lines {
		switch {
		case n == 0 || boxWithNoList.MatchString(line):
			lines[n] = "- " + boxWithNoList.ReplaceAllString(line, "$1 ")
		case strings.TrimSpace(line) != "":
			lines[n] = "  " + line
		}
	}
	listed := strings.Join(lines, "")
	if len(listsIn([]byte(listed))) == 0 {
		// With one more dash a line of dashes is a rule across the page.
		return section
	}
	return listed
}

// oddMarks are the problems of a section whose criteria start as of the client and cannot be read so.
func oddMarks(section string) []Problem {
	var found []Problem
	for _, c := range criteriaOf(inAList(section)) {
		if c.odd != "" {
			found = append(found, Problem{Text: fmt.Sprintf("the acceptance criterion %d starts with %s, which is not read as the mark of the client; "+
				"write (client), or (client, 2026-12-17) with the day on which they validated it", c.Place, strconv.Quote(c.odd))})
		}
	}
	return found
}

// isDay is also of no day, which the mark of the client may leave out.
func isDay(text string) bool {
	_, err := time.Parse(time.DateOnly, text)
	return text == "" || err == nil
}

func listsIn(section []byte) []ast.Node {
	var lists []ast.Node
	for node := blocks.Parse(text.NewReader(section)).FirstChild(); node != nil; node = node.NextSibling() {
		if node.Kind() == ast.KindList {
			lists = append(lists, node)
		}
	}
	return lists
}

func criteriaOf(section string) []Criterion {
	source := []byte(section)
	var found []Criterion
	for _, list := range listsIn(source) {
		for item := list.FirstChild(); item != nil; item = item.NextSibling() {
			if c := criterionIn(item, source); c.Text != "" {
				c.Place = len(found) + 1
				found = append(found, c)
			}
		}
	}
	return found
}

// startOf answers the place of the blanks before the text of an item, and what a write puts in place of them where they
// make the text code: a box after them would be code too, and no box when it is read again. After a tab, the place of
// the text that the parser answers may be inside it, so it is looked for in the lines, and that of a block of code may be
// after its first line.
func startOf(item ast.Node, source []byte) Criterion {
	line := bytes.LastIndexByte(source[:item.Pos()], '\n') + 1
	c := Criterion{start: line + len(markerOfItem.Find(source[line:])), before: " "}
	first := item.FirstChild()
	place := first.Pos()
	if first.Kind() == ast.KindCodeBlock {
		place = first.Lines().At(0).Start
	}
	if beside := bytes.IndexByte(source[c.start:], '\n'); beside >= 0 && place > c.start+beside {
		c.start += beside + 1
		if item, isItem := item.(*ast.ListItem); isItem {
			c.before = strings.Repeat(" ", item.Offset)
		}
	}
	c.end = len(source) - len(bytes.TrimLeft(source[c.start:], " \t"))
	return c
}

func criterionIn(item ast.Node, source []byte) Criterion {
	first := item.FirstChild()
	if first == nil {
		return Criterion{}
	}
	kind := first.Kind()
	c := startOf(item, source)
	c.isBlock = kind != ast.KindParagraph && kind != ast.KindTextBlock && kind != ast.KindCodeBlock
	if kind != ast.KindCodeBlock {
		c.start, c.before = c.end, ""
	}
	if !c.isBlock {
		start := c.end
		written := string(source[start:first.Lines().At(first.Lines().Len()-1).Stop])
		if box := boxOfCriterion.FindStringSubmatch(written); box != nil {
			c.end += len(box[0])
			c.hasBox, c.IsMet = box[1] != "", strings.EqualFold(box[1], "x")
		}
		rest := written[c.end-start:]
		if mark := markOfClient.FindStringSubmatch(rest); mark != nil && isDay(mark[1]) {
			c.end += len(mark[0])
			c.client, c.ValidatedOn = strings.TrimSpace(mark[0]), mark[1]
		} else {
			c.odd = startOfClient.FindString(rest)
		}
		c.IsOfClient = c.client != "" || c.odd != ""
		c.Text = strings.Join(strings.Fields(written[c.end-start:]), " ")
		if c.Text == "" {
			// The line is not joined with what is below it.
			c.end = start + len(strings.TrimRightFunc(written[:c.end-start], unicode.IsSpace))
		}
		first = first.NextSibling()
	}
	for ; c.Text == "" && first != nil; first = first.NextSibling() {
		c.Text = strings.Join(strings.Fields(string(first.Lines().Value(source))), " ")
	}
	return c
}
