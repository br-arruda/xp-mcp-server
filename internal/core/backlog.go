package core

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type Backlog struct {
	Iterations []BacklogIteration `json:"iterations"`
}

type BacklogIteration struct {
	id               int64
	Label            string         `json:"label"`
	Title            string         `json:"title"`
	Stories          []BacklogStory `json:"stories"`
	DoneStories      int            `json:"done_stories"`
	DiscardedStories int            `json:"discarded_stories"`
}

type BacklogStory struct {
	Label     string `json:"label"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Points    any    `json:"points,omitempty"`
	StartedBy string `json:"started_by,omitempty"`
}

func (w Workspace) ReadBacklog(project string) (Backlog, error) {
	chosen, err := w.chooseProject(project)
	if err != nil {
		return Backlog{}, err
	}
	var backlog Backlog
	err = readFrom(chosen.database, func(tx *sql.Tx) (err error) {
		backlog.Iterations, err = openIterations(tx)
		if err != nil {
			return err
		}
		for i := range backlog.Iterations {
			if backlog.Iterations[i].Stories, err = openStories(tx, backlog.Iterations[i].id); err != nil {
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
			&iteration.DoneStories, &iteration.DiscardedStories)
	}, `SELECT iteration.id, iteration.label, iteration.title,
			(SELECT COUNT(*) FROM records WHERE type = 'story' AND parent = iteration.id AND status = :done),
			(SELECT COUNT(*) FROM records WHERE type = 'story' AND parent = iteration.id AND status = :discarded)
		FROM records AS iteration
		WHERE iteration.type = 'iteration' AND iteration.status = :open ORDER BY iteration.id`,
		sql.Named("done", statusDone), sql.Named("discarded", statusDiscarded), sql.Named("open", statusOpen))
}

func openStories(tx *sql.Tx, iteration int64) ([]BacklogStory, error) {
	return queryAll(tx, func(rows *sql.Rows) (story BacklogStory, err error) {
		var points, startedBy sql.NullString
		if err := rows.Scan(&story.Label, &story.Title, &story.Status, &points, &startedBy); err != nil {
			return story, err
		}
		story.StartedBy = startedBy.String
		if !points.Valid {
			return story, nil
		}
		return story, json.Unmarshal([]byte(points.String), &story.Points)
	}, `SELECT label, title, status, document -> '$.points', document ->> '$.started_by' FROM records
		WHERE type = 'story' AND parent = :iteration AND status IN (:pending, :in_progress) ORDER BY position`,
		sql.Named("iteration", iteration), sql.Named("pending", statusPending), sql.Named("in_progress", statusInProgress))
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
