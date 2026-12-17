package records

import (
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
	hasBox     bool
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
var boxWithNoList = regexp.MustCompile(`^ {0,3}(\[[ xX]?\])[\s\p{Zs}]+`)

// Criteria answers none for what is not a story.
func (i Item) Criteria() []Criterion {
	return criteriaOf(inAList(i.AcceptanceCriteria, false))
}

// MarkCriteria answers the text of the section with the criteria in these places marked as met, those of the client on
// this day, or as not met. Any other with no box gets one.
func MarkCriteria(section string, met, notMet []int, day string) string {
	section = inAList(section, true)
	for _, c := range slices.Backward(criteriaOf(section)) {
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
		section = section[:c.start] + c.head(section) + section[c.end:]
	}
	return section
}

func (c Criterion) head(section string) string {
	head := "[ ]"
	if c.IsMet {
		head = "[x]"
	}
	if c.client != "" {
		head += " " + c.client
	}
	switch {
	case c.end > c.start && !unicode.IsSpace(lastRune(section[:c.end])):
		// Nothing was between it and what comes after.
		return head
	case c.isBlock:
		line := strings.LastIndex(section[:c.start], "\n") + 1
		return head + "\n" + strings.Repeat(" ", c.start-line)
	}
	return head + " "
}

func lastRune(text string) rune {
	last, _ := utf8.DecodeLastRuneInString(text)
	return last
}

// inAList makes one item of a section that has no list, and one of each line in it that starts with a box, which a
// reading leaves out and a write keeps. A text that cannot be the one of a section stays as it is,
// because inside an item nobody would see why.
func inAList(section string, keepsTheBoxes bool) string {
	o := outlineOf(splitLines(section), 0)
	if strings.TrimSpace(section) == "" || len(o.sections) > 0 || len(o.problems()) > 0 || len(listsIn([]byte(section))) > 0 {
		return section
	}
	lines := splitLines(section)
	for n, line := range lines {
		switch {
		case n == 0 || boxWithNoList.MatchString(line):
			box := ""
			if keepsTheBoxes {
				box = "$1 "
			}
			lines[n] = "- " + boxWithNoList.ReplaceAllString(line, box)
		case strings.TrimSpace(line) != "":
			lines[n] = "  " + line
		}
	}
	return strings.Join(lines, "")
}

// oddMarks are the problems of a section whose criteria start as of the client and cannot be read so.
func oddMarks(section string) []Problem {
	var found []Problem
	for _, c := range criteriaOf(inAList(section, true)) {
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

func criterionIn(item ast.Node, source []byte) Criterion {
	first := item.FirstChild()
	if first == nil {
		return Criterion{}
	}
	kind := first.Kind()
	c := Criterion{start: first.Pos(), end: first.Pos(), isBlock: kind != ast.KindParagraph && kind != ast.KindTextBlock}
	if !c.isBlock {
		written := string(source[c.start:first.Lines().At(first.Lines().Len()-1).Stop])
		if box := boxOfCriterion.FindStringSubmatch(written); box != nil {
			c.end += len(box[0])
			c.hasBox, c.IsMet = box[1] != "", strings.EqualFold(box[1], "x")
		}
		rest := written[c.end-c.start:]
		if mark := markOfClient.FindStringSubmatch(rest); mark != nil && isDay(mark[1]) {
			c.end += len(mark[0])
			c.client, c.ValidatedOn = strings.TrimSpace(mark[0]), mark[1]
		} else {
			c.odd = startOfClient.FindString(rest)
		}
		c.IsOfClient = c.client != "" || c.odd != ""
		c.Text = strings.Join(strings.Fields(written[c.end-c.start:]), " ")
		first = first.NextSibling()
	}
	for ; c.Text == "" && first != nil; first = first.NextSibling() {
		c.Text = strings.Join(strings.Fields(string(first.Lines().Value(source))), " ")
	}
	return c
}
