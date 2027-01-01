package records

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

const likeNumbers = "whole numbers from 1, such as [63, 77]"

func (i *inspection) checkNumbers(value *yaml.Node, name string) {
	if value.Tag == "!!null" {
		return
	}
	if value.Kind != yaml.SequenceNode {
		i.report(value.Line+1, "the field %q needs a list of numbers of stories, spikes and bugs, such as [63, 77]", name)
		return
	}
	itemType, own, _ := ItemOf(i.file)
	for _, each := range value.Content {
		number, isNumber := numberOf(each)
		switch {
		case each.Kind != yaml.ScalarNode:
			i.report(each.Line+1, "the field %q holds a list or a group of fields inside the list; write %s", name, likeNumbers)
		case !isNumber:
			i.report(each.Line+1, "%q in the field %q is not the number of a story, spike or bug; write %s", each.Value, name, likeNumbers)
		case number == own:
			i.report(each.Line+1, "the %s %d cannot depend on itself; take %d out of %q", itemType, own, own, name)
		}
		if isNumber && !slices.Contains(i.held.dependsOn, number) {
			i.held.dependsOn = append(i.held.dependsOn, number)
		}
	}
}

func numberOf(node *yaml.Node) (int, bool) {
	number, err := strconv.Atoi(node.Value)
	return number, node.Kind == yaml.ScalarNode && err == nil && number > 0
}

// listed answers nothing for no number, as the text of any field that is not given.
func listed(numbers []int) string {
	if len(numbers) == 0 {
		return ""
	}
	texts := make([]string, len(numbers))
	for n, number := range numbers {
		texts[n] = strconv.Itoa(number)
	}
	return "[" + strings.Join(texts, ", ") + "]"
}

// FollowIteration answers the file of an item with the new number of the iteration where it is, except where the base
// already had the number, which then is of another iteration.
func FollowIteration(file string, base, ours []byte, numbers map[int]int) []byte {
	in := func(content []byte) int { return Project{}.ItemWith(Item{Path: file}, content).Iteration }
	to := numbers[in(ours)]
	if to == 0 || in(base) == in(ours) {
		return ours
	}
	followed, err := Project{}.Change(file, ours, SetIteration(to))
	if err != nil {
		return ours
	}
	return followed
}

// FollowNumbers answers the file with the new number of each item that it depends on, except where the
// base already had the number, which then is of another item. Only the digits change.
func FollowNumbers(base, ours []byte, numbers map[int]int) []byte {
	d, broken := open(ours, nil)
	if broken != nil {
		return ours
	}
	var before []int
	if old, broken := open(base, nil); broken == nil {
		for _, node := range old.dependencies() {
			number, _ := numberOf(node)
			before = append(before, number)
		}
	}
	for _, node := range slices.Backward(d.dependencies()) {
		number, _ := numberOf(node)
		if to := numbers[number]; to != 0 && !slices.Contains(before, number) {
			line := []rune(d.lines[node.Line])
			d.lines[node.Line] = string(line[:node.Column-1]) + strings.Replace(string(line[node.Column-1:]), node.Value, fmt.Sprint(to), 1)
		}
	}
	return []byte(strings.Join(d.lines, ""))
}

func (d *document) dependencies() []*yaml.Node {
	if n := d.find(dependsOn); n >= 0 {
		return d.fields.Content[n+1].Content
	}
	return nil
}
