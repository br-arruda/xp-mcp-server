package core

import (
	"database/sql"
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
		if move.Version != item.Version {
			return staleVersion(item, move.Version)
		}
		target := move.Iteration
		if target == "" {
			target = item.Iteration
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
