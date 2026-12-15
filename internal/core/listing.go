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

func listIterations(tx *sql.Tx, condition string, args ...any) ([]ListedIteration, error) {
	return queryAll(tx, func(rows *sql.Rows) (listed ListedIteration, err error) {
		var closedAt, ending, reason sql.NullString
		err = rows.Scan(&listed.ID, &listed.Label, &listed.Title, &listed.Status, &listed.CreatedAt, &closedAt,
			&ending, &reason, &listed.PendingItems, &listed.InProgressItems, &listed.DoneItems, &listed.DiscardedItems)
		listed.ClosedAt, listed.Ending, listed.Reason = closedAt.String, ending.String, reason.String
		return listed, err
	}, `SELECT iteration.id, iteration.label, iteration.title, iteration.status, iteration.created_at, iteration.closed_at,
			iteration.document ->> '$.ending', iteration.document ->> '$.reason',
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
