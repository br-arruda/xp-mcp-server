package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// judgement is of the priorities and the dependencies of what is open. It only proposes, and is apart from
// what is wrong in the files.
type judgement struct {
	project records.Project
	open    []int
	items   map[int]records.Item
	// What the files of these say is not all known, and only who waits for whom is taken from it.
	unsure map[int]bool
	// For each open item, the open ones that it waits for, directly or not.
	waits map[int]map[int]bool
	// A file whose name is wrong may be the one of a number that no item has.
	isMisnamed bool
	proposals  []proposal
}

// proposal touches the open items that it speaks of.
type proposal struct {
	touches []int
	text    string
}

func proposalsIn(project records.Project, iteration records.Iteration) []string {
	return textsOf(slices.DeleteFunc(proposalsOf(project), func(p proposal) bool {
		return !slices.ContainsFunc(iteration.Items, func(item records.Item) bool { return slices.Contains(p.touches, item.Number) })
	}))
}

func textsOf(proposals []proposal) []string {
	var texts []string
	for _, p := range proposals {
		texts = append(texts, p.text)
	}
	return texts
}

func proposalsOf(project records.Project) []proposal {
	j := judgementOf(project)
	j.judgeCircles()
	for _, number := range j.open {
		if !j.unsure[number] {
			j.judgePriority(j.items[number])
			for _, needed := range j.items[number].DependsOn {
				j.judgeDependency(j.items[number], needed)
			}
			j.judgeStay(j.items[number])
		}
	}
	return j.proposals
}

func judgementOf(project records.Project) judgement {
	j := judgement{project: project, items: map[int]records.Item{}, unsure: map[int]bool{}, waits: map[int]map[int]bool{}}
	wrong := map[string]bool{}
	for _, problem := range project.Problems {
		wrong[problem.Path] = true
		j.isMisnamed = j.isMisnamed || problem.Record != ""
	}
	for _, iteration := range project.Iterations {
		for _, item := range iteration.Items {
			j.items[item.Number] = item
			j.unsure[item.Number] = j.unsure[item.Number] || wrong[item.Path]
			if iteration.Status != statusClosed && (item.Status == statusPending || item.Status == statusInProgress) {
				j.open = append(j.open, item.Number)
			}
		}
	}
	slices.Sort(j.open)
	j.open = slices.Compact(j.open)
	needs := map[int][]int{}
	for _, number := range j.open {
		needs[number] = slices.DeleteFunc(slices.Clone(j.items[number].DependsOn), func(needed int) bool { return !slices.Contains(j.open, needed) })
	}
	for _, number := range j.open {
		j.waits[number] = reachedFrom(number, needs)
	}
	return j
}

func (j *judgement) propose(touches []int, format string, values ...any) {
	j.proposals = append(j.proposals, proposal{touches: touches, text: fmt.Sprintf(format, values...)})
}

func (j *judgement) judgeCircles() {
	for _, number := range j.open {
		circle := slices.DeleteFunc(slices.Clone(j.open), func(other int) bool { return other != number && !j.inOneCircle(number, other) })
		if len(circle) > 1 && circle[0] == number {
			j.propose(circle, "%s depend on each other in a circle; take out one of the dependencies between them", inWords(circle))
		}
	}
}

func (j *judgement) inOneCircle(a, b int) bool { return j.waits[a][b] && j.waits[b][a] }

func (j *judgement) judgePriority(item records.Item) {
	var numbers []int
	var named []string
	for _, priority := range Priorities[:slices.Index(Priorities, priorityOf(item))] {
		for _, number := range j.open {
			if j.waits[number][item.Number] && !j.inOneCircle(number, item.Number) && !j.unsure[number] && priorityOf(j.items[number]) == priority {
				numbers, named = append(numbers, number), append(named, fmt.Sprintf("%d (%s)", number, priority))
			}
		}
	}
	if len(numbers) > 0 {
		j.propose(append(numbers, item.Number), "%d is %s, but is needed by %s; raise %d or lower %s",
			item.Number, priorityOf(item), strings.Join(named, ", "), item.Number, inWords(numbers))
	}
}

func (j *judgement) judgeDependency(item records.Item, number int) {
	needed, exists := j.items[number]
	switch {
	case !exists && !j.isMisnamed:
		j.propose([]int{item.Number}, "%d depends on %d, which does not exist; take %d out of what %d depends on, or correct the number", item.Number, number, number, item.Number)
	case !exists || j.unsure[number] || j.inOneCircle(item.Number, number):
	case needed.Status == statusDiscarded:
		j.propose([]int{item.Number}, "%d depends on %d, which was discarded; take %d out of what %d depends on, or put another in its place", item.Number, number, number, item.Number)
	case needed.Status == statusDeleted:
		j.propose([]int{item.Number}, "%d depends on %d, which was deleted; take %d out of what %d depends on, or %s", item.Number, number, number, item.Number, j.insteadOf(needed))
	case slices.Contains(j.open, number):
		j.judgeOrder(item, needed)
	}
}

func (j *judgement) insteadOf(deleted records.Item) string {
	if deleted.StatusBeforeDeletion == statusDiscarded || checkRecovery(j.project, deleted, deleted.StatusBeforeDeletion) != nil {
		return "put another in its place"
	}
	return fmt.Sprintf("recover %d", deleted.Number)
}

func (j *judgement) judgeOrder(item, needed records.Item) {
	if needed.Iteration > item.Iteration {
		j.propose([]int{item.Number, needed.Number}, "%d is in iteration %d, but depends on %d, which is in iteration %d; %stake %d out of what %d depends on",
			item.Number, item.Iteration, needed.Number, needed.Iteration, movesBetween(item, needed), needed.Number, item.Number)
	}
	if item.Status == statusInProgress {
		j.propose([]int{item.Number, needed.Number}, "%d is in progress, but depends on %d, which is not done; finish %d first, or take it out of what %d depends on",
			item.Number, needed.Number, needed.Number, item.Number)
	}
}

// Only what is pending changes iteration.
func movesBetween(item, needed records.Item) string {
	var moves string
	if item.Status == statusPending {
		moves = fmt.Sprintf("move %d to iteration %d, ", item.Number, needed.Iteration)
	}
	if needed.Status == statusPending {
		moves += fmt.Sprintf("move %d to iteration %d, ", needed.Number, item.Iteration)
	}
	if moves != "" {
		moves += "or "
	}
	return moves
}

// What is in progress stays, because an item changes iteration only before it is started.
func (j *judgement) judgeStay(item records.Item) {
	isNeeded := slices.ContainsFunc(j.open, func(other int) bool { return j.waits[other][item.Number] })
	if priorityOf(item) == lowPriority && item.Status == statusPending && !isNeeded {
		j.propose([]int{item.Number}, "%d is low, and nothing open depends on it; it may leave iteration %d", item.Number, item.Iteration)
	}
}
