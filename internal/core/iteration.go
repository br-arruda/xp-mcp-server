package core

import "database/sql"

type NewIteration struct {
	Project string
	Label   string
	Title   string
}

type Iteration struct {
	ID        int64  `json:"id"`
	Label     string `json:"label"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

func (w Workspace) CreateIteration(request NewIteration) (Iteration, error) {
	project, err := w.chooseProject(request.Project)
	if err != nil {
		return Iteration{}, err
	}
	iteration := Iteration{Label: request.Label, Title: request.Title, Status: "open"}
	err = writeInTransaction(project.database, func(tx *sql.Tx) error {
		return tx.QueryRow(`INSERT INTO records (type, label, title, status, parent, created_at, updated_at, document)
			VALUES ('iteration', ?, ?, ?, (SELECT id FROM records WHERE type = 'project'), `+now+`, `+now+`, '{}')
			RETURNING id, created_at`,
			iteration.Label, iteration.Title, iteration.Status).Scan(&iteration.ID, &iteration.CreatedAt)
	})
	return iteration, err
}
