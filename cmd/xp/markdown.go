package main

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// inMarkdown prints what a reading command answers.
func inMarkdown(stdout io.Writer, write func(io.Writer) error) func() error {
	return func() error {
		var markdown strings.Builder
		if err := write(&markdown); err != nil {
			return err
		}
		shown, err := shownAt(stdout, markdown.String())
		if err != nil {
			return err
		}
		_, err = io.WriteString(fileOf(stdout), shown)
		return err
	}
}

type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

func (p *printer) field(name, value string) {
	if value != "" {
		p.printf("- **%s:** %s\n", name, inline(value))
	}
}

// list takes lines that are markdown already. With none of them there is nothing to introduce.
func (p *printer) list(introduction string, lines []string) {
	if len(lines) == 0 {
		return
	}
	p.printf("\n%s\n\n", introduction)
	for _, line := range lines {
		p.printf("- %s\n", strings.ReplaceAll(line, "\n", "\n  "))
	}
}

// table has its columns aligned, so that it is also read as it is.
func (p *printer) table(headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	lines := [][]string{headers, make([]string, len(headers))}
	for _, row := range rows {
		cells := make([]string, len(row))
		for n, cell := range row {
			cells[n] = strings.ReplaceAll(inline(cell), "|", `\|`)
		}
		lines = append(lines, cells)
	}
	for _, line := range lines {
		for n, cell := range line {
			widths[n] = max(widths[n], lipgloss.Width(cell))
		}
	}
	for n, width := range widths {
		lines[1][n] = strings.Repeat("-", max(width, 3))
	}
	p.printf("\n")
	for _, line := range lines {
		for n, cell := range line {
			p.printf("| %s%s ", cell, strings.Repeat(" ", max(widths[n], 3)-lipgloss.Width(cell)))
		}
		p.printf("|\n")
	}
}

var markdownOfGitHub = goldmark.New(goldmark.WithExtensions(extension.GFM))

// inline is for a text of one line, such as a title. Its code and its links are markdown; when it has anything else that
// markdown would take as a mark, all of it is shown as it was typed.
func inline(given string) string {
	given = visibleInALine(given)
	if !strings.ContainsAny(given, `\*_~<&[`) || isPlain(given) {
		return given
	}
	return strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "~", `\~`, "<", `\<`, "&", `\&`, "[", `\[`).Replace(given)
}

var escapeOrEntity = regexp.MustCompile(`\\[[:punct:]]|&#?\w+;`)

func isPlain(given string) bool {
	if escapeOrEntity.MatchString(given) {
		return false
	}
	// What comes before it takes away the meaning that a mark has only at the start of a line.
	document := markdownOfGitHub.Parser().Parse(text.NewReader([]byte("Title: " + given)))
	for node := document.FirstChild().FirstChild(); node != nil; node = node.NextSibling() {
		switch node.Kind() {
		case ast.KindText, ast.KindCodeSpan, ast.KindAutoLink:
		default:
			return false
		}
	}
	return true
}
