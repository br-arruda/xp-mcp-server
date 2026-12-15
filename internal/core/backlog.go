package core

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type Backlog struct {
	Project          string             `json:"project"`
	Iterations       []BacklogIteration `json:"iterations"`
	ClosedIterations int                `json:"closed_iterations"`
}

type BacklogIteration struct {
	id             int64
	Label          string        `json:"label"`
	Title          string        `json:"title"`
	Items          []BacklogItem `json:"items"`
	DoneItems      int           `json:"done_items"`
	DiscardedItems int           `json:"discarded_items"`
}

type BacklogItem struct {
	Type      string `json:"type"`
	Label     string `json:"label"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Points    any    `json:"points,omitempty"`
	TimeBox   string `json:"time_box,omitempty"`
	StartedBy string `json:"started_by,omitempty"`
}

func (w Workspace) ReadBacklog(project string) (Backlog, error) {
	chosen, err := w.chooseProject(project)
	if err != nil {
		return Backlog{}, err
	}
	backlog := Backlog{Project: chosen.label}
	err = readFrom(chosen.database, func(tx *sql.Tx) (err error) {
		backlog.Iterations, err = openIterations(tx)
		if err != nil {
			return err
		}
		err = tx.QueryRow(`SELECT COUNT(*) FROM records WHERE type = 'iteration' AND status = ?`, statusClosed).
			Scan(&backlog.ClosedIterations)
		if err != nil {
			return err
		}
		for i := range backlog.Iterations {
			if backlog.Iterations[i].Items, err = openItems(tx, backlog.Iterations[i].id); err != nil {
				return err
			}
		}
		return nil
	})
	return backlog, err
}

func openIterations(tx *sql.Tx) ([]BacklogIteration, error) {
	return queryAll(tx, func(rows *sql.Rows) (iteration BacklogIteration, err error) {
		return iteration, rows.Scan(&iteration.id, &iteration.Label, &iteration.Title,
			&iteration.DoneItems, &iteration.DiscardedItems)
	}, `SELECT iteration.id, iteration.label, iteration.title,
			(SELECT COUNT(*) FROM records WHERE type IN `+itemTypes+` AND parent = iteration.id AND status = :done),
			(SELECT COUNT(*) FROM records WHERE type IN `+itemTypes+` AND parent = iteration.id AND status = :discarded)
		FROM records AS iteration
		WHERE iteration.type = 'iteration' AND iteration.status = :open ORDER BY iteration.id`,
		sql.Named("done", statusDone), sql.Named("discarded", statusDiscarded), sql.Named("open", statusOpen))
}

func openItems(tx *sql.Tx, iteration int64) ([]BacklogItem, error) {
	return queryAll(tx, func(rows *sql.Rows) (BacklogItem, error) { return scanItem(rows) },
		`SELECT `+itemColumns+` FROM records AS item
		WHERE item.type IN `+itemTypes+` AND item.parent = :iteration AND item.status IN (:pending, :in_progress)
		ORDER BY item.position`,
		sql.Named("iteration", iteration), sql.Named("pending", statusPending), sql.Named("in_progress", statusInProgress))
}

const itemColumns = `item.type, item.label, item.title, item.status,
	CASE item.type WHEN 'story' THEN item.document -> '$.points' END,
	CASE item.type WHEN 'spike' THEN item.document ->> '$.time_box' END,
	item.document ->> '$.started_by'`

func scanItem(rows *sql.Rows, before ...any) (item BacklogItem, err error) {
	var points, timeBox, startedBy sql.NullString
	columns := append(before, &item.Type, &item.Label, &item.Title, &item.Status, &points, &timeBox, &startedBy)
	if err := rows.Scan(columns...); err != nil {
		return item, err
	}
	item.TimeBox, item.StartedBy = timeBox.String, startedBy.String
	if !points.Valid {
		return item, nil
	}
	return item, json.Unmarshal([]byte(points.String), &item.Points)
}

func queryAll[T any](tx *sql.Tx, scan func(*sql.Rows) (T, error), query string, args ...any) (_ []T, err error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, item)
	}
	return all, rows.Err()
}
