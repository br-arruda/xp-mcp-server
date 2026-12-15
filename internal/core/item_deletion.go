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
		item, err = findItem(tx, project.label, labels.Label)
		return err
	})
	return item, err
}

func checkRecovery(tx *sql.Tx, project string, item Item, status string) error {
	if err := item.refuseUnlessDeleted(); err != nil {
		return err
	}
	if status != item.StatusBeforeDeletion {
		return fmt.Errorf(`%s %q was %s when it was deleted, and it comes back only as %s; `+
			`"xp status" changes its status after the recovery, under the usual rules`,
			item.Type, item.Label, item.StatusBeforeDeletion, item.StatusBeforeDeletion)
	}
	if status == statusDiscarded {
		return refuseIfFinished(tx, item.Iteration)
	}
	if status != statusPending && status != statusInProgress {
		return nil
	}
	_, err := findOpenIteration(tx, project, item.Iteration, "a closed iteration never holds an open item")
	return err
}

func refuseIfFinished(tx *sql.Tx, iteration string) error {
	var ending, closedAt sql.NullString
	err := tx.QueryRow(`SELECT document ->> '$.ending', closed_at FROM records WHERE type = 'iteration' AND label = ?`,
		iteration).Scan(&ending, &closedAt)
	if err != nil || ending.String != endingFinished {
		return err
	}
	return fmt.Errorf("iteration %q closed as finished on %s; a discarded item would contradict it", iteration, closedAt.String)
}

type DeletedItems struct {
	Project string        `json:"project"`
	Items   []DeletedItem `json:"items"`
}

type DeletedItem struct {
	Type                 string `json:"type"`
	Label                string `json:"label"`
	Iteration            string `json:"iteration"`
	Title                string `json:"title"`
	StatusBeforeDeletion string `json:"status_before_deletion"`
	DeletedAt            string `json:"deleted_at"`
}

func (w Workspace) ReadDeletedItems(project string) (DeletedItems, error) {
	chosen, err := w.chooseProject(project)
	if err != nil {
		return DeletedItems{}, err
	}
	deleted := DeletedItems{Project: chosen.label}
	err = readFrom(chosen.database, func(tx *sql.Tx) (err error) {
		deleted.Items, err = queryAll(tx, func(rows *sql.Rows) (item DeletedItem, err error) {
			return item, rows.Scan(&item.Type, &item.Label, &item.Iteration, &item.Title,
				&item.StatusBeforeDeletion, &item.DeletedAt)
		}, `SELECT item.type, item.label, iteration.label, item.title,
				item.document ->> '$.status_before_deletion', item.document ->> '$.deleted_at'
			FROM records AS item JOIN records AS iteration ON iteration.id = item.parent
			WHERE item.type IN `+itemTypes+` AND item.status = ? ORDER BY item.document ->> '$.deleted_at', item.id`,
			statusDeleted)
		return err
	})
	return deleted, err
}

func (w Workspace) ReadDeletedItem(labels ItemLabels) (Item, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Item{}, err
	}
	var item Item
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItemEvenDeleted(tx, project.label, labels.Label)
		if err != nil {
			return err
		}
		return item.refuseUnlessDeleted()
	})
	return item, err
}

func (item Item) refuseUnlessDeleted() error {
	if item.Status != statusDeleted {
		return fmt.Errorf("%s %q is not deleted", item.Type, item.Label)
	}
	return nil
}
