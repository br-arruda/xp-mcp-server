package records

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

const replacement = 'é'

// The library writes a character such as an emoji as an escape, so it is asked with another letter
// in its place only whether the text needs quotes, and which.
func (f field) write(text string, quoted bool) (string, error) {
	if f.isList() || f.correct != nil && f.correct(text) == "" {
		return text, nil
	}
	if !utf8.ValidString(text) {
		return "", fmt.Errorf("the text %q of the field %q has bytes that are not UTF-8 text; give it in UTF-8", text, f.name)
	}
	if strings.ContainsAny(text, "\n"+hiddenBreaks) {
		return dump(text, yaml.DoubleQuotedStyle)
	}
	var style yaml.Style
	if quoted {
		style = yaml.SingleQuotedStyle
	}
	written, err := dump(strings.Map(asAccented, text), style)
	switch {
	case err != nil:
		return "", err
	case strings.HasPrefix(written, `"`):
		return dump(text, yaml.DoubleQuotedStyle)
	case strings.HasPrefix(written, "'"):
		return "'" + strings.ReplaceAll(text, "'", "''") + "'", nil
	default:
		return text, nil
	}
}

func dump(text string, style yaml.Style) (string, error) {
	var asked any = text
	if style != 0 {
		asked = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text, Style: style}
	}
	written, err := yaml.Dump(asked, yaml.WithLineWidth(-1))
	return strings.TrimSuffix(string(written), "\n"), err
}

func asAccented(r rune) rune {
	if r > 0xFFFF {
		return replacement
	}
	return r
}
