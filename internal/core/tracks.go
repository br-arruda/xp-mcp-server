package core

import (
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// tracksOf draws the open items of an iteration. In a line, what is after a ">" waits for all that is
// right before it, and what no line puts in sequence, with the numbers that are in more than one line
// followed from one to the other, can go in parallel. The last line has the items that are tied to no other.
func (p plan) tracksOf(project records.Project, iteration records.Iteration) []string {
	needs := p.needsOfAll(project)
	var numbers []int
	for _, item := range p.inOrder(iteration.Items) {
		isOpen := item.Status == statusPending || item.Status == statusInProgress
		if isOpen && !slices.Contains(numbers, item.Number) {
			numbers = append(numbers, item.Number)
		}
	}
	return drawTracks(numbers, sequenceOf(numbers, needs))
}

// needsOfAll answers, by number, what each item needs; two files with one number need what both do.
func (p plan) needsOfAll(project records.Project) map[int][]int {
	needs := map[int][]int{}
	for _, item := range allItems(project) {
		needs[item.Number] = append(needs[item.Number], p.needs(item)...)
	}
	return needs
}

// sequence answers, for each item, those that come before it, directly or not.
type sequence map[int][]int

// What an item waits for through one of another iteration counts as well. In a circle each item waits for
// every other, and they are put in the order in which they are listed.
func sequenceOf(numbers []int, needs map[int][]int) sequence {
	waits := map[int]map[int]bool{}
	for _, number := range numbers {
		waits[number] = reachedFrom(number, needs)
	}
	before := sequence{}
	for n, number := range numbers {
		for m, other := range numbers {
			if m != n && waits[number][other] && (m < n || !waits[other][number]) {
				before[number] = append(before[number], other)
			}
		}
	}
	return before
}

func reachedFrom(number int, needs map[int][]int) map[int]bool {
	reached := map[int]bool{}
	for left := slices.Clone(needs[number]); len(left) > 0; left = left[1:] {
		if !reached[left[0]] {
			reached[left[0]] = true
			left = append(left, needs[left[0]]...)
		}
	}
	return reached
}

// rightBefore leaves out what one of the others already waits for.
func (s sequence) rightBefore(number int) []int {
	return slices.DeleteFunc(slices.Clone(s[number]), func(first int) bool {
		return slices.ContainsFunc(s[number], func(between int) bool { return slices.Contains(s[between], first) })
	})
}

// The items that wait for exactly the same ones are the step after those, and a line goes on while there
// is a step after the whole of its last one.
func drawTracks(numbers []int, before sequence) []string {
	var steps []string
	after, isTied, isAfter := map[string][]int{}, map[int]bool{}, map[string]bool{}
	for _, number := range numbers {
		if needed := before.rightBefore(number); len(needed) > 0 {
			step := inWords(needed)
			if after[step] == nil {
				steps = append(steps, step)
			}
			after[step] = append(after[step], number)
			for _, tied := range append(needed, number) {
				isTied[tied] = true
			}
		}
	}
	for _, next := range after {
		isAfter[inWords(next)] = true
	}
	var lines []string
	for _, step := range steps {
		if isAfter[step] {
			continue
		}
		line := []string{step}
		for next := after[step]; next != nil; next = after[inWords(next)] {
			line = append(line, inWords(next))
		}
		lines = append(lines, strings.Join(line, " > "))
	}
	if alone := slices.DeleteFunc(slices.Clone(numbers), func(number int) bool { return isTied[number] }); len(alone) > 0 {
		lines = append(lines, inWords(alone))
	}
	return lines
}
