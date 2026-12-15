package core

import (
	"database/sql"
	"errors"
	"fmt"
)

type ItemMove struct {
	Project   string
	Label     string
	Version   string
	Before    string
	Iteration string
}

func (w Workspace) ChangeItemPosition(move ItemMove) (Item, error) {
	project, err := w.chooseProject(move.Project)
	if err != nil {
		return Item{}, err
	}
	labels := ItemLabels{Project: move.Project, Label: move.Label}
	var item Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItem(tx, project.label, labels)
		if err != nil {
			return err
		}
		target, err := checkMove(item, move)
		if err != nil {
			return err
		}
		iteration, err := findOpenIteration(tx, project.label, target, onlyToAnOpenIteration)
		if err != nil {
			return err
		}
		position, err := freePosition(tx, item, iteration, target, move.Before)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE records SET parent = ?, position = ?, updated_at = `+now+` WHERE id = ?`,
			iteration, position, item.ID)
		if err != nil {
			return err
		}
		item, err = findItem(tx, project.label, labels)
		return err
	})
	return item, err
}

const onlyToAnOpenIteration = "a story or spike goes only to an open iteration"

func checkMove(item Item, move ItemMove) (target string, err error) {
	if err := item.refuseIfClosed(); err != nil {
		return "", err
	}
	if move.Before == item.Label {
		return "", fmt.Errorf("%s %q cannot go before itself", item.Type, item.Label)
	}
	if move.Version != item.Version {
		return "", staleVersion(item, move.Version)
	}
	if move.Iteration == "" || move.Iteration == item.Iteration {
		return item.Iteration, nil
	}
	if item.Status != statusPending {
		return "", fmt.Errorf("%s %q is %s since %s; only a pending %s changes iteration, because the work "+
			"started on it belongs to the iteration it was started in", item.Type, item.Label, item.Status, item.since(), item.Type)
	}
	return move.Iteration, nil
}

func findOpenIteration(tx *sql.Tx, project, label, refusal string) (int64, error) {
	iteration, err := findIteration(tx, project, label)
	if err != nil {
		return 0, err
	}
	var status string
	var closedAt sql.NullString
	if err := tx.QueryRow(`SELECT status, closed_at FROM records WHERE id = ?`, iteration).Scan(&status, &closedAt); err != nil {
		return 0, err
	}
	if status != statusOpen {
		return 0, fmt.Errorf("iteration %q is %s since %s; %s", label, status, closedAt.String, refusal)
	}
	return iteration, nil
}

func freePosition(tx *sql.Tx, item Item, iteration int64, target, before string) (position int64, err error) {
	if before == "" {
		err = tx.QueryRow(`SELECT COALESCE(MAX(position), 0) + 1 FROM records
			WHERE type IN `+itemTypes+` AND parent = ? AND id != ?`, iteration, item.ID).Scan(&position)
		return position, err
	}
	err = tx.QueryRow(`SELECT position FROM records WHERE type IN `+itemTypes+` AND parent = ? AND label = ?`,
		iteration, before).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("story or spike %q is not in iteration %q", before, target)
	}
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(`UPDATE records SET position = position + 1
		WHERE type IN `+itemTypes+` AND parent = ? AND position >= ? AND id != ?`, iteration, position, item.ID)
	return position, err
}
