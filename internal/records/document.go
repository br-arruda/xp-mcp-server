package records

import (
	"strings"

	"go.yaml.in/yaml/v4"
)

const mark = "---"

// The line of a node of the fields is also the index of its line in the file, because the fields
// start on the second one.
type document struct {
	lines   []string
	closing int
	fields  *yaml.Node
}

func open(content []byte) (document, error) {
	d := document{lines: splitLines(string(content)), fields: &yaml.Node{Kind: yaml.MappingNode}}
	for d.closing = 1; d.closing < len(d.lines) && !isMark(d.lines[d.closing]); d.closing++ {
	}
	var root yaml.Node
	top := strings.Join(d.lines[1:d.closing], "")
	if strings.TrimSpace(top) == "" {
		return d, nil
	}
	if err := yaml.Load([]byte(top), &root); err != nil {
		return d, err
	}
	d.fields = root.Content[0]
	return d, nil
}

func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	return lines[:len(lines)-1+min(1, len(lines[len(lines)-1]))]
}

func isMark(line string) bool {
	return strings.TrimRight(line, " \t\r\n") == mark
}
