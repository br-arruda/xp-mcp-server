package core

import (
	"io/fs"
	"path"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Backlog struct {
	Project          string             `json:"project"`
	Iterations       []BacklogIteration `json:"iterations"`
	ClosedIterations int                `json:"closed_iterations"`
	Problems         []string           `json:"problems,omitempty"`
}

type BacklogIteration struct {
	Number         int           `json:"number"`
	Title          string        `json:"title"`
	Items          []BacklogItem `json:"items"`
	DoneItems      int           `json:"done_items"`
	DiscardedItems int           `json:"discarded_items"`
}

type BacklogItem struct {
	Type     string `json:"type"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Priority string `json:"priority"`
	// What an open item depends on and is not done.
	Needs     []int  `json:"needs,omitempty"`
	Points    int    `json:"points,omitempty"`
	TimeBox   string `json:"time_box,omitempty"`
	StartedBy string `json:"started_by,omitempty"`
}

func (p plan) inBacklog(item records.Item) BacklogItem {
	return BacklogItem{
		Priority: priorityOf(item), Needs: p.needs(item),
		Type: item.Type, Number: item.Number, Title: item.Title, Status: item.Status, Points: item.Points,
		TimeBox: item.TimeBox, StartedBy: item.StartedBy,
	}
}

// What is not known to be closed is listed, so that a status that cannot be read hides nothing.
func (w Workspace) ReadBacklog(project string) (Backlog, error) {
	backlog := Backlog{Iterations: []BacklogIteration{}}
	err := w.read(project, func(project records.Project, _ fs.FS) error {
		backlog.Project, backlog.Problems = project.Label, w.problems(project.Problems)
		plan := planOf(project)
		for _, held := range project.Iterations {
			if held.Status == statusClosed {
				backlog.ClosedIterations++
				continue
			}
			iteration := BacklogIteration{
				Number: held.Number, Title: held.Title, Items: []BacklogItem{},
				DoneItems: itemsIn(held, statusDone), DiscardedItems: itemsIn(held, statusDiscarded),
			}
			for _, item := range plan.inOrder(held.Items) {
				if !slices.Contains([]string{statusDone, statusDiscarded}, item.Status) {
					iteration.Items = append(iteration.Items, plan.inBacklog(item))
				}
			}
			backlog.Iterations = append(backlog.Iterations, iteration)
		}
		return nil
	})
	return backlog, err
}

func itemsIn(iteration records.Iteration, status string) int {
	count := 0
	for _, item := range iteration.Items {
		if item.Status == status {
			count++
		}
	}
	return count
}

type Iterations struct {
	Project    string            `json:"project"`
	Iterations []ListedIteration `json:"iterations"`
	Problems   []string          `json:"problems,omitempty"`
}

type ListedIteration struct {
	Iteration
	PendingItems    int `json:"pending_items"`
	InProgressItems int `json:"in_progress_items"`
	DoneItems       int `json:"done_items"`
	DiscardedItems  int `json:"discarded_items"`
}

func (w Workspace) ReadIterations(project, status string) (Iterations, error) {
	if status != "" && !slices.Contains(iterationStatuses, status) {
		return Iterations{}, unknownStatus(iterationType, status, iterationStatuses)
	}
	iterations := Iterations{Iterations: []ListedIteration{}}
	err := w.read(project, func(project records.Project, _ fs.FS) error {
		iterations.Project, iterations.Problems = project.Label, w.problems(project.Problems)
		for _, held := range project.Iterations {
			if status == "" || held.Status == status {
				iterations.Iterations = append(iterations.Iterations, ListedIteration{
					Iteration: w.answerIteration(held), PendingItems: itemsIn(held, statusPending),
					InProgressItems: itemsIn(held, statusInProgress), DoneItems: itemsIn(held, statusDone),
					DiscardedItems: itemsIn(held, statusDiscarded),
				})
			}
		}
		return nil
	})
	return iterations, err
}

type WholeIteration struct {
	Project string `json:"project"`
	Iteration
	Items    []ListedItem `json:"items"`
	Problems []string     `json:"problems,omitempty"`
}

func (w Workspace) ReadIteration(project, given string) (WholeIteration, error) {
	number, err := parseIterationNumber(given)
	if err != nil {
		return WholeIteration{}, err
	}
	whole := WholeIteration{}
	err = w.read(project, func(project records.Project, _ fs.FS) error {
		held, err := findIteration(project, number)
		if err != nil {
			return err
		}
		whole.Project, whole.Iteration = project.Label, w.answerIteration(held)
		whole.Items = planOf(project).list(held, ItemFilter{})
		whole.Problems = w.problems(problemsOf(project, inFolder(path.Dir(held.Path))))
		return nil
	})
	return whole, err
}

type ItemFilter struct {
	Project   string
	Type      string
	Iteration string
	Status    string
}

type Items struct {
	Project  string       `json:"project"`
	Items    []ListedItem `json:"items"`
	Problems []string     `json:"problems,omitempty"`
}

type ListedItem struct {
	Iteration int `json:"iteration"`
	BacklogItem
}

func (w Workspace) ReadItems(filter ItemFilter) (Items, error) {
	if filter.Status != "" && !slices.Contains(itemStatuses, filter.Status) {
		return Items{}, unknownStatus("item", filter.Status, itemStatuses)
	}
	items := Items{Items: []ListedItem{}}
	err := w.read(filter.Project, func(project records.Project, _ fs.FS) error {
		items.Project, items.Problems = project.Label, w.problems(project.Problems)
		iterations := project.Iterations
		if filter.Iteration != "" {
			number, err := parseIterationNumber(filter.Iteration)
			if err != nil {
				return err
			}
			only, err := findIteration(project, number)
			if err != nil {
				return err
			}
			iterations = []records.Iteration{only}
		}
		plan := planOf(project)
		for _, iteration := range iterations {
			items.Items = append(items.Items, plan.list(iteration, filter)...)
		}
		return nil
	})
	return items, err
}

func (p plan) list(iteration records.Iteration, filter ItemFilter) []ListedItem {
	listed := []ListedItem{}
	for _, item := range p.inOrder(iteration.Items) {
		if (filter.Type == "" || item.Type == filter.Type) &&
			(filter.Status == "" || item.Status == filter.Status) {
			listed = append(listed, ListedItem{Iteration: item.Iteration, BacklogItem: p.inBacklog(item)})
		}
	}
	return listed
}
