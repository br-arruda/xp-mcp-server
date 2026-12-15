package core

import "database/sql"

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
		return tx.QueryRow(`UPDATE records SET status = ?, closed_at = `+now+`, updated_at = `+now+`,
				document = json_set(document, '$.ending', ?)
			WHERE id = ? RETURNING id, title, created_at, closed_at`,
			iteration.Status, iteration.Ending, id).Scan(&iteration.ID, &iteration.Title, &iteration.CreatedAt, &iteration.ClosedAt)
	})
	return iteration, err
}
