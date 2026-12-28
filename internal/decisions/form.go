package decisions

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extended "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// TableHeader is how the table of the form is found, the same in every language.
const TableHeader = "| Line | When |"

type condition int

const (
	always condition = iota
	optional
	// whenSaid is when another line has a word.
	whenSaid
)

type place int

const (
	atTheTop place = iota
	isSection
	inASection
)

type row struct {
	text  string
	place place
	// The row of the section that the line is in.
	section int
	when    condition
	// The row of the line that has to have the word.
	sayer int
	said  string
	word  *regexp.Regexp
}

// Form is what every decision of a folder has, by the table in one of them.
type Form struct {
	// The decision with the table, or nothing when the folder has none.
	File string
	rows []row
}

var (
	quoted  = regexp.MustCompile("^`(.+)`$")
	whenSay = regexp.MustCompile("^when `([^`]+)` says `([^`]+)`$")
)

// FormIn answers the form that the decisions of the folder follow, with no file when none of them has the table.
func FormIn(folder string) (Form, error) {
	files, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Form{}, err
	}
	var form Form
	for _, one := range files {
		if one.IsDir() || filepath.Ext(one.Name()) != ".md" {
			continue
		}
		file := filepath.Join(folder, one.Name())
		content, err := os.ReadFile(file)
		if err != nil {
			return Form{}, err
		}
		source := withLF(content)
		table := tableIn(source)
		if table == nil {
			continue
		}
		if form.File != "" {
			return Form{}, fmt.Errorf("both %s and %s have the table `%s` that says the form of the decisions; keep it in one", form.File, file, TableHeader)
		}
		form.File = file
		if form.rows, err = rowsOf(table, source); err != nil {
			return Form{}, fmt.Errorf("%s:%w", file, err)
		}
	}
	return form, nil
}

func withLF(content []byte) []byte { return bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n")) }

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table)).Parser()

func parse(source []byte) ast.Node { return markdown.Parse(text.NewReader(source)) }

func lineAt(source []byte, position int) int { return bytes.Count(source[:position], []byte("\n")) + 1 }

func tableIn(source []byte) ast.Node {
	for node := parse(source).FirstChild(); node != nil; node = node.NextSibling() {
		if node.Kind() == extended.KindTable && slices.Equal(cellsOf(node.FirstChild(), source), []string{"Line", "When"}) {
			return node
		}
	}
	return nil
}

func cellsOf(line ast.Node, source []byte) []string {
	var cells []string
	for cell := line.FirstChild(); cell != nil; cell = cell.NextSibling() {
		cells = append(cells, strings.TrimSpace(string(cell.Lines().Value(source))))
	}
	return cells
}

// wholeWord does not use \b, which knows only the letters of ASCII.
func wholeWord(word string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pM\pN])` + regexp.QuoteMeta(word) + `(?:$|[^\pL\pM\pN])`)
}

// rowsOf refuses with the line of what cannot be followed first, as in "3: this row ...".
func rowsOf(table ast.Node, source []byte) ([]row, error) {
	var rows []row
	var lines []int
	sayers := map[int]string{}
	section := -1
	for node := table.FirstChild().NextSibling(); node != nil; node = node.NextSibling() {
		cells, line := cellsOf(node, source), lineAt(source, node.Pos())
		if !utf8.ValidString(cells[0] + cells[1]) {
			return nil, fmt.Errorf("%d: this row has bytes that are not UTF-8 text; save the file as UTF-8", line)
		}
		given := quoted.FindStringSubmatch(cells[0])
		if given == nil {
			return nil, fmt.Errorf("%d: this row has no line between backticks", line)
		}
		one := row{text: given[1], section: section}
		switch {
		case strings.HasPrefix(one.text, "## "):
			one.place, section = isSection, len(rows)
		case section >= 0:
			one.place = inASection
		}
		said := whenSay.FindStringSubmatch(cells[1])
		switch {
		case said != nil:
			one.when, one.said, one.word = whenSaid, said[2], wholeWord(said[2])
			sayers[len(rows)] = said[1]
		case cells[1] == "optional":
			one.when = optional
		case cells[1] != "always":
			return nil, fmt.Errorf("%d: this row does not say when; write `always`, `optional` or when `<start of a line>` says `<word>`", line)
		}
		rows, lines = append(rows, one), append(lines, line)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%d: the table has no row", lineAt(source, table.Pos()))
	}
	for n := range rows {
		start, needsOne := sayers[n]
		if !needsOne {
			continue
		}
		rows[n].sayer = slices.IndexFunc(rows, func(r row) bool { return strings.HasPrefix(r.text, start) })
		if rows[n].sayer < 0 {
			return nil, fmt.Errorf("%d: no row of the table starts with `%s`", lines[n], start)
		}
	}
	return rows, nil
}
