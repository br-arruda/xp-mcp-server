package core

import (
	"database/sql"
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
		iteration, err := findIteration(tx, project.label, target)
		if err != nil {
			return err
		}
		position, err := freePosition(tx, item, iteration, move.Before)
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

func checkMove(item Item, move ItemMove) (target string, err error) {
	if err := item.refuseIfClosed(); err != nil {
		return "", err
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

func freePosition(tx *sql.Tx, item Item, iteration int64, before string) (position int64, err error) {
	if before == "" {
		err = tx.QueryRow(`SELECT COALESCE(MAX(position), 0) + 1 FROM records
			WHERE type IN `+itemTypes+` AND parent = ? AND id != ?`, iteration, item.ID).Scan(&position)
		return position, err
	}
	err = tx.QueryRow(`SELECT position FROM records WHERE type IN `+itemTypes+` AND parent = ? AND label = ?`,
		iteration, before).Scan(&position)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(`UPDATE records SET position = position + 1
		WHERE type IN `+itemTypes+` AND parent = ? AND position >= ? AND id != ?`, iteration, position, item.ID)
	return position, err
}
