package core

import (
	"database/sql"
	"fmt"
)

func (w Workspace) DeleteItem(labels ItemLabels) (Item, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Item{}, err
	}
	var item Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItemEvenDeleted(tx, project.label, labels.Label)
		if err != nil {
			return err
		}
		if item.Status == statusDeleted {
			return fmt.Errorf("%s %q is already deleted since %s", item.Type, item.Label, item.DeletedAt)
		}
		_, err = tx.Exec(`UPDATE records SET status = ?,
				document = json_set(document, '$.status_before_deletion', status, '$.deleted_at', `+now+`)
			WHERE id = ?`, statusDeleted, item.ID)
		if err != nil {
			return err
		}
		item, err = findItemEvenDeleted(tx, project.label, labels.Label)
		return err
	})
	return item, err
}

type ItemRecovery struct {
	Project string
	Label   string
	Status  string
}

func (w Workspace) RecoverItem(recovery ItemRecovery) (Item, error) {
	project, err := w.chooseProject(recovery.Project)
	if err != nil {
		return Item{}, err
	}
	labels := ItemLabels{Project: recovery.Project, Label: recovery.Label}
	var item Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItemEvenDeleted(tx, project.label, recovery.Label)
		if err != nil {
			return err
		}
		if err := checkRecovery(tx, project.label, item, recovery.Status); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE records SET status = document ->> '$.status_before_deletion',
				document = json_remove(document, '$.status_before_deletion', '$.deleted_at')
			WHERE id = ?`, item.ID)
		if err != nil {
			return err
		}
		item, err = findItem(tx, project.label, labels)
		return err
	})
	return item, err
}

func checkRecovery(tx *sql.Tx, project string, item Item, status string) error {
	if item.Status != statusDeleted {
		return fmt.Errorf("%s %q is not deleted", item.Type, item.Label)
	}
	if status != item.StatusBeforeDeletion {
		return fmt.Errorf(`%s %q was %s when it was deleted, and it comes back only as %s; `+
			`"xp status" changes its status after the recovery, under the usual rules`,
			item.Type, item.Label, item.StatusBeforeDeletion, item.StatusBeforeDeletion)
	}
	if status != statusPending && status != statusInProgress {
		return nil
	}
	_, err := findOpenIteration(tx, project, item.Iteration, "a closed iteration never holds an open item")
	return err
}
