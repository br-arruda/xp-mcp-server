package records

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

const likeTags = "words of letters and digits, which may have - _ . or / after the first letter or digit, such as [cli, docs]"

func (i *inspection) checkTags(value *yaml.Node, name string) {
	if value.Tag == "!!null" {
		return
	}
	if value.Kind != yaml.SequenceNode {
		i.report(value.Line+1, "the field %q needs a list of words, such as [cli, docs]", name)
		return
	}
	for _, each := range value.Content {
		switch {
		case each.Kind != yaml.ScalarNode:
			i.report(each.Line+1, "the field %q holds a list or a group of fields inside the list; write %s", name, likeTags)
		case !isTag(Tag(each.Value)):
			i.report(each.Line+1, "%q in the field %q is not a word; write %s", each.Value, name, likeTags)
		default:
			i.held.tags = withTag(i.held.tags, Tag(each.Value))
		}
	}
}

// Tag answers a tag as xp compares and writes it: one is the same with other capitals and with spaces around it.
func Tag(given string) string { return strings.ToLower(strings.TrimSpace(given)) }

func isTag(tag string) bool {
	for n, r := range tag {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && (n == 0 || !strings.ContainsRune("-_./", r)) {
			return false
		}
	}
	return tag != ""
}

func withTag(tags []string, tag string) []string {
	if slices.Contains(tags, tag) {
		return tags
	}
	return append(tags, tag)
}

// Tags answers the tags given as xp writes them, each once in the order in which it came first, or refuses one that is
// not a word.
func Tags(given []string) ([]string, error) {
	var tags []string
	for _, each := range given {
		tag := Tag(each)
		if !isTag(tag) {
			return nil, fmt.Errorf("%q is not a tag; give %s", each, likeTags)
		}
		tags = withTag(tags, tag)
	}
	return tags, nil
}

// listedTags answers nothing for no tag, as the text of any field that is not given.
func listedTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return "[" + strings.Join(tags, ", ") + "]"
}

// joinTags keeps what each side added and takes out what either took out, when both changed the tags: a tag added on
// one host is no conflict with another added on the other. What cannot be read as tags joins as any field does.
func joinTags(versions [3]part, lines JoinLines) (string, bool, error) {
	base, ours, theirs := versions[0].text, versions[1].text, versions[2].text
	if ours == theirs || base == ours || base == theirs {
		return joinPart(versions, lines)
	}
	var read [3][]string
	var beside [3]string
	for n, version := range versions {
		tags, comment, areTags := tagsIn(version.text)
		if !areTags {
			return joinPart(versions, lines)
		}
		read[n], beside[n] = tags, comment
	}
	tookOut := func(side []string) func(string) bool {
		return func(tag string) bool { return slices.Contains(read[0], tag) && !slices.Contains(side, tag) }
	}
	var joined []string
	for _, tag := range slices.Concat(slices.DeleteFunc(slices.Clone(read[1]), tookOut(read[2])), slices.DeleteFunc(slices.Clone(read[2]), tookOut(read[1]))) {
		joined = withTag(joined, tag)
	}
	if len(joined) == 0 {
		return "", true, nil
	}
	return tagsField + ": " + listedTags(joined) + cmp.Or(beside[1], beside[2]) + "\n", true, nil
}

// tagsIn answers the tags of the text of the field, which may be absent, and the comment beside its line, with the
// spaces before it, as SetField keeps it.
func tagsIn(text string) (tags []string, beside string, areTags bool) {
	if text == "" {
		return nil, "", true
	}
	fields, broken := parseFields(text)
	if broken != nil || len(fields.Content) != 2 || fields.Content[1].Kind != yaml.SequenceNode && fields.Content[1].Tag != "!!null" {
		return nil, "", false
	}
	for _, each := range fields.Content[1].Content {
		if each.Kind != yaml.ScalarNode || !isTag(Tag(each.Value)) {
			return nil, "", false
		}
		tags = withTag(tags, Tag(each.Value))
	}
	first, _, _ := strings.Cut(text, "\n")
	if comment := commentOf(fields.Content[0], fields.Content[1]); comment != "" && strings.HasSuffix(first, comment) {
		at := len(first) - len(comment)
		beside = first[len(strings.TrimRight(first[:at], " \t")):]
	}
	return tags, beside, true
}
