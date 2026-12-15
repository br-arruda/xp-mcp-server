package core

import (
	"database/sql"
	"fmt"
	"strings"
)

type IterationClosing struct {
	Project string
	Label   string
}

const endingFinished = "finished"

func (w Workspace) CloseIteration(closing IterationClosing) (Iteration, error) {
	project, err := w.chooseProject(closing.Project)
	if err != nil {
		return Iteration{}, err
	}
	iteration := Iteration{Label: closing.Label, Status: statusClosed, Ending: endingFinished}
	err = writeInTransaction(project.database, func(tx *sql.Tx) error {
		id, err := findIteration(tx, project.label, closing.Label)
		if err != nil {
			return err
		}
		if err := refuseOpenItems(tx, id, closing.Label); err != nil {
			return err
		}
		return tx.QueryRow(`UPDATE records SET status = ?, closed_at = `+now+`, updated_at = `+now+`,
				document = json_set(document, '$.ending', ?)
			WHERE id = ? RETURNING id, title, created_at, closed_at`,
			iteration.Status, iteration.Ending, id).Scan(&iteration.ID, &iteration.Title, &iteration.CreatedAt, &iteration.ClosedAt)
	})
	return iteration, err
}

func refuseOpenItems(tx *sql.Tx, iteration int64, label string) error {
	items, err := openItems(tx, iteration)
	if err != nil || len(items) == 0 {
		return err
	}
	open := make([]string, len(items))
	for i, item := range items {
		open[i] = fmt.Sprintf("%s %q (%s)", item.Type, item.Label, item.Status)
	}
	return fmt.Errorf("iteration %q still has open items: %s; it closes only when each is done or discarded",
		label, strings.Join(open, ", "))
}
