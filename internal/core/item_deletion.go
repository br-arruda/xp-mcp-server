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
