package records

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const lineBreak = "<br>"

var (
	titleLine  = regexp.MustCompile(`^#(?:[ \t]|\r?\n?$)`)
	lineBreaks = strings.NewReplacer("\r\n", lineBreak, "\n", lineBreak, "\r", lineBreak)
)

// titleAt answers the line of the title, and whether it has one: another may be the first of the text.
func (d document) titleAt() (line int, isTitle bool) {
	line, end := withoutEmpty(d.lines, d.closing+1, len(d.lines))
	return line, line < end && titleLine.MatchString(d.lines[line])
}

func (d document) title() string {
	line, isTitle := d.titleAt()
	if !isTitle {
		return ""
	}
	return strings.ReplaceAll(strings.Trim(d.lines[line][1:], yamlSpaces), lineBreak, "\n")
}

// textStart answers the first line of the text of a record, which its title is not part of.
func (d document) textStart(accepted schema) int {
	if line, isTitle := d.titleAt(); accepted.isTitled && isTitle {
		return line + 1
	}
	return d.closing + 1
}

func headingOf(title string) (string, error) {
	if !utf8.ValidString(title) {
		return "", fmt.Errorf("the title %q has bytes that are not UTF-8 text; give it in UTF-8", title)
	}
	return "# " + lineBreaks.Replace(strings.Trim(title, yamlSpaces)), nil
}

func (d *document) setTitle(title string) error {
	heading, err := headingOf(title)
	if err != nil {
		return err
	}
	newLine := lineEnd(d.lines[0])
	if line, isTitle := d.titleAt(); isTitle {
		d.replace(line, line+1, heading+lineEnd(d.lines[line]))
		return nil
	}
	// The last line of a text stays as it is, also with no end.
	if d.closing == len(d.lines)-1 {
		d.endLastLine(newLine)
	}
	d.replace(d.closing+1, d.closing+1, heading+newLine)
	return nil
}

func (i *inspection) checkTitle() {
	if !i.schema.isTitled {
		return
	}
	if i.held.title = i.title(); i.held.title != "" {
		return
	}
	line, isEmpty := i.titleAt()
	if !isEmpty {
		line = -1
	}
	i.report(line+1, "the %s has no title; write it in the first line below the fields, after a # and a space, such as # A title", i.schema.record)
}
