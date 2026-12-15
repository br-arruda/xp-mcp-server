package core

import (
	"database/sql"
	"errors"
	"fmt"
)

type NewIteration struct {
	Project string
	Label   string
	Title   string
}

type Iteration struct {
	ID        int64      `json:"id"`
	Label     string     `json:"label"`
	Title     string     `json:"title"`
	Status    string     `json:"status"`
	CreatedAt string     `json:"created_at"`
	ClosedAt  string     `json:"closed_at,omitempty"`
	Ending    string     `json:"ending,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	TextPlace *TextPlace `json:"text_place,omitempty"`
}

func (w Workspace) CreateIteration(request NewIteration) (Iteration, error) {
	if err := checkLabelAndTitle("iteration", request.Label, request.Title); err != nil {
		return Iteration{}, err
	}
	project, err := w.chooseProject(request.Project)
	if err != nil {
		return Iteration{}, err
	}
	iteration := Iteration{Label: request.Label, Title: request.Title, Status: statusOpen}
	err = writeInTransaction(project.database, func(tx *sql.Tx) error {
		var parent int64
		if err := tx.QueryRow(`SELECT id FROM records WHERE type = 'project'`).Scan(&parent); err != nil {
			return err
		}
		taken, err := labelTaken(tx, "iteration", parent, iteration.Label)
		if err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("iteration %q already exists in project %q", iteration.Label, project.label)
		}
		return tx.QueryRow(`INSERT INTO records (type, label, title, status, parent, created_at, updated_at, document)
			VALUES ('iteration', ?, ?, ?, ?, `+now+`, `+now+`, '{}')
			RETURNING id, created_at`,
			iteration.Label, iteration.Title, iteration.Status, parent).Scan(&iteration.ID, &iteration.CreatedAt)
	})
	return iteration, err
}

const onlyToAnOpenIteration = "a story or spike goes only to an open iteration"

func findOpenIteration(tx *sql.Tx, project, label, refusal string) (int64, error) {
	var iteration int64
	var status string
	var closedAt sql.NullString
	err := tx.QueryRow(`SELECT id, status, closed_at FROM records WHERE type = 'iteration' AND label = ?`, label).
		Scan(&iteration, &status, &closedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("iteration %q does not exist in project %q", label, project)
	}
	if err != nil {
		return 0, err
	}
	if status != statusOpen {
		return 0, fmt.Errorf("iteration %q is %s since %s; %s", label, status, closedAt.String, refusal)
	}
	return iteration, nil
}
