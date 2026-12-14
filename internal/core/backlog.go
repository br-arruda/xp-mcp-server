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
	Label  string `json:"label"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Points any    `json:"points,omitempty"`
}

func (w Workspace) ReadBacklog(project string) (Backlog, error) {
	chosen, err := w.chooseProject(project)
	if err != nil {
		return Backlog{}, err
	}
	var backlog Backlog
	err = readFrom(chosen.database, func(db *sql.DB) (err error) {
		backlog.Iterations, err = openIterations(db)
		if err != nil {
			return err
		}
		for i := range backlog.Iterations {
			if backlog.Iterations[i].Stories, err = openStories(db, backlog.Iterations[i].id); err != nil {
				return err
			}
		}
		return nil
	})
	return backlog, err
}

func openIterations(db *sql.DB) ([]BacklogIteration, error) {
	return queryAll(db, func(rows *sql.Rows) (iteration BacklogIteration, err error) {
		return iteration, rows.Scan(&iteration.id, &iteration.Label, &iteration.Title,
			&iteration.DoneStories, &iteration.DiscardedStories)
	}, `SELECT iteration.id, iteration.label, iteration.title,
			(SELECT COUNT(*) FROM records WHERE type = 'story' AND parent = iteration.id AND status = :done),
			(SELECT COUNT(*) FROM records WHERE type = 'story' AND parent = iteration.id AND status = :discarded)
		FROM records AS iteration
		WHERE iteration.type = 'iteration' AND iteration.status = :open ORDER BY iteration.id`,
		sql.Named("done", storyDone), sql.Named("discarded", storyDiscarded), sql.Named("open", statusOpen))
}

func openStories(db *sql.DB, iteration int64) ([]BacklogStory, error) {
	return queryAll(db, func(rows *sql.Rows) (story BacklogStory, err error) {
		var points sql.NullString
		if err := rows.Scan(&story.Label, &story.Title, &story.Status, &points); err != nil || !points.Valid {
			return story, err
		}
		return story, json.Unmarshal([]byte(points.String), &story.Points)
	}, `SELECT label, title, status, document -> '$.points' FROM records
		WHERE type = 'story' AND parent = :iteration AND status IN (:pending, :in_progress) ORDER BY position`,
		sql.Named("iteration", iteration), sql.Named("pending", storyPending), sql.Named("in_progress", storyInProgress))
}

func queryAll[T any](db *sql.DB, scan func(*sql.Rows) (T, error), query string, args ...any) (_ []T, err error) {
	rows, err := db.Query(query, args...)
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
