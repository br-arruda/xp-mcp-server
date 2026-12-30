package core

import (
	"cmp"
	"fmt"
	"io/fs"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// CriteriaLeft has the items with acceptance criteria not met, by iteration, and in each first the ones that hold back the
// most open items, of any iteration.
type CriteriaLeft struct {
	Project  string             `json:"project"`
	Items    []ItemWithCriteria `json:"items"`
	Problems []string           `json:"problems,omitempty"`
}

type ItemWithCriteria struct {
	// Only where the items of several projects are together.
	Project         string `json:"-"`
	Number          int    `json:"number"`
	Type            string `json:"type"`
	Title           string `json:"title"`
	NeedsRefinement bool   `json:"needs_refinement,omitempty"`
	Iteration       int    `json:"iteration,omitempty"`
	Priority        string `json:"priority"`
	Status          string `json:"status"`
	Blocked         string `json:"blocked,omitempty"`
	BlockedAt       string `json:"blocked_at,omitempty"`
	// Of all its criteria, also when only those of the client are listed.
	Met   int `json:"met"`
	Total int `json:"total"`
	// How many open items wait for it, directly or through others.
	WaitingItems int             `json:"waiting_items"`
	NotMet       []CriterionLeft `json:"not_met"`
	// The status as a list for a person has it.
	State string `json:"-"`
}

type CriterionLeft struct {
	Place      int    `json:"place"`
	Text       string `json:"text"`
	IsOfClient bool   `json:"is_of_client,omitempty"`
	// A day written by hand beside the mark of the client, which a criterion not met may still have.
	ValidatedOn string `json:"validated_on,omitempty"`
}

// CriteriaFilter with nothing chooses the open items of the open iterations; an item given is chosen whatever its status
// and its iteration, unless they are given too.
type CriteriaFilter struct {
	Project   string
	Iteration string
	Status    string
	Item      string
	// Only what starts with (client).
	OfClient bool
}

func (w Workspace) ReadCriteriaLeft(filter CriteriaFilter) (CriteriaLeft, error) {
	if filter.Status != "" && !slices.Contains(listedStatuses, filter.Status) {
		return CriteriaLeft{}, unknownStatus("item", filter.Status, listedStatuses)
	}
	left := CriteriaLeft{Items: []ItemWithCriteria{}}
	err := w.read(filter.Project, func(project records.Project, _ fs.FS) error {
		left.Project, left.Problems = project.Label, w.problems(project.ToCorrect())
		chosen, err := filter.choose(project)
		if err == nil {
			left.Items = planOf(project).criteriaLeft(project, chosen, filter.OfClient)
		}
		return err
	})
	return left, err
}

func (f CriteriaFilter) choose(project records.Project) ([]records.Item, error) {
	plan := planOf(project)
	items, err := plan.itemsIn(project, f.Iteration)
	if err != nil {
		return nil, err
	}
	if f.Iteration == "" && f.Item == "" {
		items = nil
		for _, iteration := range project.Iterations {
			if iteration.Status != statusClosed {
				items = append(items, plan.inOrder(iteration.Items)...)
			}
		}
	}
	number := 0
	if f.Item != "" {
		item, err := findItem(project, ItemName{Number: f.Item})
		if err != nil {
			return nil, err
		}
		if item.Type == spikeType {
			return nil, fmt.Errorf("%d is a spike, which has no acceptance criteria", item.Number)
		}
		number = item.Number
	}
	return slices.DeleteFunc(items, func(item records.Item) bool {
		isChosen := isOfStatus(item, f.Status) || f.Status == "" && (number != 0 || item.IsOpen())
		return number != 0 && item.Number != number || !isChosen
	}), nil
}

// itemsIn answers, in the order of a list, the items of an iteration or of the backlog or, with none given, of all of them.
func (p plan) itemsIn(project records.Project, place string) ([]records.Item, error) {
	iterations, unplanned := project.Iterations, project.Backlog
	if place != "" {
		number, err := parsePlace(place)
		if err != nil {
			return nil, err
		}
		iterations = nil
		if number > 0 {
			only, err := findIteration(project, number)
			if err != nil {
				return nil, err
			}
			iterations, unplanned = []records.Iteration{only}, nil
		}
	}
	var items []records.Item
	for _, iteration := range iterations {
		items = append(items, p.inOrder(iteration.Items)...)
	}
	return append(items, byPriority(unplanned)...), nil
}

// criteriaLeft keeps the order of the items given after their iteration, how many wait for each and its priority.
func (p plan) criteriaLeft(project records.Project, items []records.Item, ofClient bool) []ItemWithCriteria {
	waiting := p.waitingFor(project)
	listed := []ItemWithCriteria{}
	for _, item := range items {
		criteria := item.Criteria()
		one := ItemWithCriteria{
			Number: item.Number, Type: item.Type, Title: item.Title, NeedsRefinement: item.IsToRefine(), Iteration: item.Iteration, Priority: priorityOf(item), Status: item.Status,
			Total: len(criteria), WaitingItems: waiting[item.Number], State: p.state(item),
		}
		for _, c := range criteria {
			switch {
			case c.IsMet:
				one.Met++
			case c.IsOfClient || !ofClient:
				one.NotMet = append(one.NotMet, CriterionLeft{Place: c.Place, Text: c.Text, IsOfClient: c.IsOfClient, ValidatedOn: c.ValidatedOn})
			}
		}
		if item.IsBlocked() {
			one.Blocked, one.BlockedAt = item.Blocked, item.BlockedAt
		}
		if len(one.NotMet) > 0 {
			listed = append(listed, one)
		}
	}
	slices.SortStableFunc(listed, func(a, b ItemWithCriteria) int {
		return cmp.Or(cmp.Compare(a.Iteration, b.Iteration), cmp.Compare(b.WaitingItems, a.WaitingItems),
			cmp.Compare(slices.Index(Priorities, a.Priority), slices.Index(Priorities, b.Priority)))
	})
	return listed
}

// waitingFor answers, by number, how many open items wait for each, directly or through others.
func (p plan) waitingFor(project records.Project) map[int]int {
	needs := p.needsOfAll(project)
	waiting := map[int]int{}
	for _, item := range allItems(project) {
		if item.IsOpen() {
			for number := range reachedFrom(item.Number, needs) {
				if number != item.Number {
					waiting[number]++
				}
			}
		}
	}
	return waiting
}

// validationsWaiting counts the criteria of the client not met in what is open of the open iterations.
func (p plan) validationsWaiting(project records.Project) int {
	chosen, _ := CriteriaFilter{}.choose(project)
	count := 0
	for _, item := range p.criteriaLeft(project, chosen, true) {
		count += len(item.NotMet)
	}
	return count
}
