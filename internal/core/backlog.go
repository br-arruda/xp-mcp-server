package core

import (
	"database/sql"
	"errors"
)

type Backlog struct {
	Iterations []BacklogIteration `json:"iterations"`
}

type BacklogIteration struct {
	Label string `json:"label"`
	Title string `json:"title"`
}

func (w Workspace) ReadBacklog(project string) (Backlog, error) {
	chosen, err := w.chooseProject(project)
	if err != nil {
		return Backlog{}, err
	}
	backlog := Backlog{Iterations: []BacklogIteration{}}
	err = readFrom(chosen.database, func(db *sql.DB) (err error) {
		backlog.Iterations, err = openIterations(db)
		return err
	})
	return backlog, err
}

func openIterations(db *sql.DB) (_ []BacklogIteration, err error) {
	rows, err := db.Query(`SELECT label, title FROM records WHERE type = 'iteration' AND status = 'open' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	iterations := []BacklogIteration{}
	for rows.Next() {
		var iteration BacklogIteration
		if err := rows.Scan(&iteration.Label, &iteration.Title); err != nil {
			return nil, err
		}
		iterations = append(iterations, iteration)
	}
	return iterations, rows.Err()
}
