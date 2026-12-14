package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const now = `strftime('%Y-%m-%dT%H:%M:%fZ')`

const schema = `
CREATE TABLE IF NOT EXISTS records (
	id INTEGER PRIMARY KEY,
	type TEXT NOT NULL,
	label TEXT NOT NULL,
	title TEXT,
	status TEXT NOT NULL,
	parent INTEGER REFERENCES records (id),
	position INTEGER,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	closed_at TEXT,
	document TEXT NOT NULL
)`

type projectDocument struct {
	Repository repositoryIdentity `json:"repository"`
}

type repositoryIdentity struct {
	Host string `json:"host"`
	Path string `json:"path"`
}

type Project struct {
	ID        int64  `json:"id"`
	Label     string `json:"label"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

func (w Workspace) CreateProject(label string) (Project, error) {
	if err := ValidateProjectLabel(label); err != nil {
		return Project{}, err
	}
	if _, err := w.projectsFolder(); err != nil {
		return Project{}, err
	}
	path := w.databasePath(label)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Project{}, err
	}
	var project Project
	err := writeInTransaction(path, func(tx *sql.Tx) (err error) {
		project, err = recordProject(tx, label, w.identity())
		return err
	})
	return project, err
}

func recordProject(tx *sql.Tx, label string, identity repositoryIdentity) (Project, error) {
	if _, err := tx.Exec(schema); err != nil {
		return Project{}, err
	}
	var project Project
	var host, path sql.NullString
	err := tx.QueryRow(`SELECT id, label, status, created_at,
		document ->> '$.repository.host', document ->> '$.repository.path'
		FROM records WHERE type = 'project'`).
		Scan(&project.ID, &project.Label, &project.Status, &project.CreatedAt, &host, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return insertProject(tx, label, identity)
	}
	if err != nil {
		return Project{}, err
	}
	if !host.Valid || !path.Valid {
		return Project{}, fmt.Errorf("the project record in the folder %q is incomplete: it lacks the host or the path of its repository", label)
	}
	recorded := repositoryIdentity{Host: host.String, Path: path.String}
	if project.Label != label {
		return Project{}, recordOfAnotherProject(label, project.Label)
	}
	if err := checkBelongs(label, recorded, identity); err != nil {
		return Project{}, err
	}
	return project, nil
}

func (w Workspace) identity() repositoryIdentity {
	return repositoryIdentity{Host: w.repository.Host, Path: w.repository.Organization + "/" + w.repository.Name}
}

func checkBelongs(label string, recorded, identity repositoryIdentity) error {
	if recorded != identity {
		return fmt.Errorf("project %q belongs to the repository %s/%s, not to %s/%s",
			label, recorded.Host, recorded.Path, identity.Host, identity.Path)
	}
	return nil
}

func insertProject(tx *sql.Tx, label string, identity repositoryIdentity) (Project, error) {
	document, err := json.Marshal(projectDocument{Repository: identity})
	if err != nil {
		return Project{}, err
	}
	project := Project{Label: label, Status: statusOpen}
	err = tx.QueryRow(`INSERT INTO records (type, label, status, created_at, updated_at, document)
		VALUES ('project', ?, ?, `+now+`, `+now+`, ?) RETURNING id, created_at`,
		label, project.Status, string(document)).Scan(&project.ID, &project.CreatedAt)
	return project, err
}
