package core

import (
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Iterations struct {
	Project    string            `json:"project"`
	Iterations []ListedIteration `json:"iterations"`
}

type ListedIteration struct {
	Iteration
	PendingItems    int `json:"pending_items"`
	InProgressItems int `json:"in_progress_items"`
	DoneItems       int `json:"done_items"`
	DiscardedItems  int `json:"discarded_items"`
}

func (w Workspace) ReadIterations(project, status string) (Iterations, error) {
	if status != "" && status != statusOpen && status != statusClosed {
		return Iterations{}, unknownStatus("iteration", status, []string{statusOpen, statusClosed})
	}
	chosen, err := w.chooseProject(project)
	if err != nil {
		return Iterations{}, err
	}
	iterations := Iterations{Project: chosen.label}
	err = readFrom(chosen.database, func(tx *sql.Tx) (err error) {
		iterations.Iterations, err = listIterations(tx, `:status = '' OR iteration.status = :status`, sql.Named("status", status))
		return err
	})
	return iterations, err
}

type WholeIteration struct {
	Project string `json:"project"`
	Iteration
	Items []ListedItem `json:"items"`
}

func (w Workspace) ReadIteration(project, label string) (WholeIteration, error) {
	chosen, err := w.chooseProject(project)
	if err != nil {
		return WholeIteration{}, err
	}
	whole := WholeIteration{Project: chosen.label}
	err = readFrom(chosen.database, func(tx *sql.Tx) error {
		found, err := findIteration(tx, chosen.label, label)
		if err != nil {
			return err
		}
		whole.Iteration = found.Iteration
		whole.Items, err = listItems(tx, ItemFilter{Iteration: label})
		return err
	})
	return whole, err
}

func listIterations(tx *sql.Tx, condition string, args ...any) ([]ListedIteration, error) {
	return queryAll(tx, func(rows *sql.Rows) (listed ListedIteration, err error) {
		var closedAt, ending, reason, text sql.NullString
		err = rows.Scan(&listed.ID, &listed.Label, &listed.Title, &listed.Status, &listed.CreatedAt, &closedAt,
			&ending, &reason, &text, &listed.PendingItems, &listed.InProgressItems, &listed.DoneItems, &listed.DiscardedItems)
		if err != nil {
			return listed, err
		}
		listed.ClosedAt, listed.Ending, listed.Reason = closedAt.String, ending.String, reason.String
		listed.TextPlace = answeredPlace(text)
		return listed, nil
	}, `SELECT iteration.id, iteration.label, iteration.title, iteration.status, iteration.created_at, iteration.closed_at,
			iteration.document ->> '$.ending', iteration.document ->> '$.reason', iteration.document -> '$.text_place',
			`+itemsIn(statusPending)+`, `+itemsIn(statusInProgress)+`, `+itemsIn(statusDone)+`, `+itemsIn(statusDiscarded)+`
		FROM records AS iteration
		WHERE iteration.type = 'iteration' AND (`+condition+`) ORDER BY iteration.id`, args...)
}

func itemsIn(status string) string {
	return `(SELECT COUNT(*) FROM records WHERE type IN ` + itemTypes + ` AND parent = iteration.id AND status = '` + status + `')`
}

func unknownStatus(recordType, status string, known []string) error {
	quoted := slices.Clone(known)
	for i, each := range quoted {
		quoted[i] = strconv.Quote(each)
	}
	return fmt.Errorf("unknown %s status %q; use one of %s", recordType, status, strings.Join(quoted, ", "))
}

type ItemFilter struct {
	Project   string
	Type      string
	Iteration string
	Status    string
}

type Items struct {
	Project string       `json:"project"`
	Items   []ListedItem `json:"items"`
}

type ListedItem struct {
	Iteration string `json:"iteration"`
	BacklogItem
	TextPlace *TextPlace `json:"text_place,omitempty"`
}

func (w Workspace) ReadItems(filter ItemFilter) (Items, error) {
	if filter.Status != "" && !slices.Contains(itemStatuses, filter.Status) {
		return Items{}, unknownStatus("item", filter.Status, itemStatuses)
	}
	chosen, err := w.chooseProject(filter.Project)
	if err != nil {
		return Items{}, err
	}
	items := Items{Project: chosen.label}
	err = readFrom(chosen.database, func(tx *sql.Tx) (err error) {
		if filter.Iteration != "" {
			if _, err := findIteration(tx, chosen.label, filter.Iteration); err != nil {
				return err
			}
		}
		items.Items, err = listItems(tx, filter)
		return err
	})
	return items, err
}

func listItems(tx *sql.Tx, filter ItemFilter) ([]ListedItem, error) {
	return queryAll(tx, func(rows *sql.Rows) (listed ListedItem, err error) {
		var text sql.NullString
		if listed.BacklogItem, err = scanItem(rows, &listed.Iteration, &text); err != nil {
			return listed, err
		}
		listed.TextPlace = answeredPlace(text)
		return listed, nil
	}, `SELECT iteration.label, item.document -> '$.text_place', `+itemColumns+`
		FROM records AS item JOIN records AS iteration ON iteration.id = item.parent
		WHERE item.type IN `+itemTypes+` AND item.status != :deleted
			AND (:type = '' OR item.type = :type)
			AND (:iteration = '' OR iteration.label = :iteration)
			AND (:status = '' OR item.status = :status)
		ORDER BY iteration.id, item.position`,
		sql.Named("deleted", statusDeleted), sql.Named("type", filter.Type),
		sql.Named("iteration", filter.Iteration), sql.Named("status", filter.Status))
}

func findIteration(tx *sql.Tx, project, label string) (ListedIteration, error) {
	found, err := listIterations(tx, `iteration.label = :label`, sql.Named("label", label))
	if err != nil {
		return ListedIteration{}, err
	}
	if len(found) == 0 {
		return ListedIteration{}, fmt.Errorf("iteration %q does not exist in project %q", label, project)
	}
	return found[0], nil
}

type Projects struct {
	Projects []ListedProject `json:"projects"`
}

type ListedProject struct {
	Label   string `json:"label"`
	Status  string `json:"status,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// A folder that is not a project of this repository is listed with its problem rather than
// refusing the whole list, because the person needs the labels most when one of them is wrong.
func (w Workspace) ReadProjects() (Projects, error) {
	entries, err := w.listProjects()
	if err != nil {
		return Projects{}, err
	}
	projects := Projects{Projects: []ListedProject{}}
	for _, entry := range entries {
		listed := ListedProject{Label: entry.label, Status: entry.status}
		problem := entry.problem
		if problem == nil && entry.incomplete {
			problem = incompleteRecord(entry.label)
		}
		if problem == nil {
			problem = checkBelongs(entry.label, entry.repository, w.identity())
		}
		if problem != nil {
			listed = ListedProject{Label: entry.label, Problem: problem.Error()}
		}
		projects.Projects = append(projects.Projects, listed)
	}
	return projects, nil
}
