package core

import (
	"cmp"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	stateReady   = "ready"
	stateBlocked = "blocked"
	stateWaiting = "waiting"

	insanePriority = "insane"
	lowPriority    = "low"
	lowestPriority = "lowest"
)

// NormalPriority is the one of an item that says none.
const NormalPriority = "normal"

// Priorities and States are in the order in which a list has them.
var (
	Priorities = []string{insanePriority, "high", NormalPriority, lowPriority, lowestPriority}
	States     = []string{statusInProgress, stateReady, stateBlocked, stateWaiting, statusPending, "", statusDone, statusDiscarded}
)

func priorityOf(item records.Item) string { return cmp.Or(item.Priority, NormalPriority) }

// plan tells in what order the items of a project are to be done, from which of them are done, and which
// have something to correct.
type plan struct{ done, toCorrect map[int]bool }

func planOf(project records.Project) plan {
	p := plan{done: map[int]bool{}, toCorrect: map[int]bool{}}
	wrong := map[string]bool{}
	for _, problem := range project.ToCorrect() {
		wrong[problem.Path] = true
	}
	for _, item := range allItems(project) {
		p.done[item.Number] = item.Status == statusDone
		// By its number, because of two files with one number only the second has the problem.
		p.toCorrect[item.Number] = p.toCorrect[item.Number] || wrong[item.Path]
	}
	return p
}

func (p plan) needs(item records.Item) []int {
	var open []int
	for _, number := range item.DependsOn {
		if !p.done[number] && item.IsOpen() {
			open = append(open, number)
		}
	}
	return open
}

// state is the status, with what is blocked told apart, and what is pending by whether it can start, which nothing in
// the backlog can.
func (p plan) state(item records.Item) string {
	switch {
	case item.IsBlocked():
		return stateBlocked
	case item.Status != statusPending:
		return item.Status
	case len(p.needs(item)) > 0:
		return stateWaiting
	case item.IsUnplanned():
		return statusPending
	}
	return stateReady
}

// inOrder has the most urgent first, and leaves out the deleted items, which no list has.
func (p plan) inOrder(items []records.Item) []records.Item {
	groups := map[string][]records.Item{}
	for _, item := range items {
		groups[p.state(item)] = append(groups[p.state(item)], item)
	}
	var ordered []records.Item
	for _, state := range States {
		slices.SortStableFunc(groups[state], func(a, b records.Item) int {
			return cmp.Or(cmp.Compare(slices.Index(Priorities, priorityOf(a)), slices.Index(Priorities, priorityOf(b))), cmp.Compare(a.Number, b.Number))
		})
		if state == stateBlocked || state == stateWaiting {
			groups[state] = afterWhatTheyNeed(groups[state])
		}
		ordered = append(ordered, groups[state]...)
	}
	return byUrgency(ordered, func(item records.Item) int { return urgencyOf(item.Type, item.Priority, item.IsOpen()) })
}

// byPriority is the order of the backlog, where nothing starts and so no state or type comes first.
func byPriority(unplanned []records.Item) []records.Item {
	items := slices.DeleteFunc(slices.Clone(unplanned), func(item records.Item) bool { return item.Status == statusDeleted })
	slices.SortStableFunc(items, func(a, b records.Item) int {
		if a.IsOpen() != b.IsOpen() {
			return cmp.Compare(slices.Index([]bool{true, false}, a.IsOpen()), slices.Index([]bool{true, false}, b.IsOpen()))
		}
		return cmp.Or(cmp.Compare(slices.Index(Priorities, priorityOf(a)), slices.Index(Priorities, priorityOf(b))), cmp.Compare(a.Number, b.Number))
	})
	return items
}

const (
	urgentInsaneBug = iota
	urgentInsane
	urgentBug
	notUrgent
)

// urgencyOf puts what is insane, which the person wants before everything else, and then the bugs over every state.
func urgencyOf(itemType, priority string, isOpen bool) int {
	isBug, isInsane := itemType == bugType, priority == insanePriority
	switch {
	case !isOpen:
		return notUrgent
	case isInsane && isBug:
		return urgentInsaneBug
	case isInsane:
		return urgentInsane
	case isBug:
		return urgentBug
	}
	return notUrgent
}

func byUrgency[T any](items []T, urgency func(T) int) []T {
	slices.SortStableFunc(items, func(a, b T) int { return cmp.Compare(urgency(a), urgency(b)) })
	return items
}

// afterWhatTheyNeed keeps the order, except that an item waits for those that it depends on, where they
// are listed too.
func afterWhatTheyNeed(items []records.Item) []records.Item {
	left := slices.Clone(items)
	var ordered []records.Item
	for len(left) > 0 {
		next := slices.IndexFunc(left, func(item records.Item) bool { return firstNeeded(item, left) < 0 })
		if next < 0 {
			next = inCircle(left)
		}
		ordered = append(ordered, left[next])
		left = slices.Delete(left, next, next+1)
	}
	return ordered
}

func firstNeeded(item records.Item, items []records.Item) int {
	return slices.IndexFunc(items, func(other records.Item) bool { return slices.Contains(item.DependsOn, other.Number) })
}

// When each item needs another of them, going from one to what it needs ends in a circle.
func inCircle(items []records.Item) int {
	at, passed := 0, map[int]bool{}
	for !passed[at] {
		passed[at] = true
		at = firstNeeded(items[at], items)
	}
	return at
}

// asTheyWereDone has then what is open, in the order that it had, and last what was discarded.
func asTheyWereDone(items []records.Item) []records.Item {
	group := func(item records.Item) int {
		return slices.Index([]bool{item.Status == statusDone, item.Status != statusDiscarded, true}, true)
	}
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(a, b records.Item) int {
		if group(a) != group(b) || group(a) == 1 {
			return cmp.Compare(group(a), group(b))
		}
		return cmp.Or(InstantOf(a.ClosedAt).Compare(InstantOf(b.ClosedAt)), cmp.Compare(a.Number, b.Number))
	})
	return ordered
}
