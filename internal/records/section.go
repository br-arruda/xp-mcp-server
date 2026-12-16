package records

import (
	"regexp"
	"strings"
)

var (
	headingLine = regexp.MustCompile(`^ {0,3}##(?:[ \t]+(.*?))?(?:[ \t]+#+)?\s*$`)
	fenceLine   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*?)\\s*$")
)

type section struct {
	name    string
	heading int
	end     int
}

func (d document) sections() []section {
	var found []section
	fence := ""
	for n := d.closing + 1; n < len(d.lines); n++ {
		if fence != "" {
			if closes(d.lines[n], fence) {
				fence = ""
			}
			continue
		}
		if fence = opensFence(d.lines[n]); fence != "" {
			continue
		}
		if name, isHeading := headingOf(d.lines[n]); isHeading {
			if len(found) > 0 {
				found[len(found)-1].end = n
			}
			found = append(found, section{name: name, heading: n, end: len(d.lines)})
		}
	}
	return found
}

func headingOf(line string) (string, bool) {
	found := headingLine.FindStringSubmatch(line)
	if found == nil {
		return "", false
	}
	return found[1], true
}

func opensFence(line string) string {
	found := fenceLine.FindStringSubmatch(line)
	if found == nil || found[1][0] == '`' && strings.Contains(found[2], "`") {
		return ""
	}
	return found[1]
}

func closes(line, fence string) bool {
	found := fenceLine.FindStringSubmatch(line)
	return found != nil && found[2] == "" && strings.HasPrefix(found[1], fence)
}

func (s section) isNamed(name string) bool {
	return strings.EqualFold(s.name, name)
}

func (d document) textOf(s section) (first, end int) {
	return withoutEmpty(d.lines, s.heading+1, s.end)
}

// The empty lines around a text are layout, and stay out of it.
func withoutEmpty(lines []string, first, end int) (int, int) {
	for first < end && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	for end > first && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return first, end
}

func withoutEmptyLinesAround(text string) string {
	lines := splitLines(text)
	first, end := withoutEmpty(lines, 0, len(lines))
	return plainText(strings.Join(lines[first:end], ""))
}

func (d document) read(s section) string {
	first, end := d.textOf(s)
	return plainText(strings.Join(d.lines[first:end], ""))
}

func plainText(text string) string {
	return strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}
