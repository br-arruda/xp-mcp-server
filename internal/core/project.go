package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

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

func (w Workspace) CreateProject(label string) error {
	if err := ValidateProjectLabel(label); err != nil {
		return err
	}
	path := DatabasePath(w.home, w.repository.Organization, w.repository.Name, label)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	identity := repositoryIdentity{
		Host: w.repository.Host,
		Path: w.repository.Organization + "/" + w.repository.Name,
	}
	record := func(tx *sql.Tx) error { return recordProject(tx, label, identity) }
	if err := createIfMissing(path, record); err != nil {
		return err
	}
	return writeInTransaction(path, record)
}

func recordProject(tx *sql.Tx, label string, identity repositoryIdentity) error {
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	var recorded repositoryIdentity
	err := tx.QueryRow(`SELECT document ->> '$.repository.host', document ->> '$.repository.path'
		FROM records WHERE type = 'project'`).Scan(&recorded.Host, &recorded.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return insertProject(tx, label, identity)
	}
	if err != nil {
		return err
	}
	if recorded != identity {
		return fmt.Errorf("project %q belongs to the repository %s/%s, not to %s/%s",
			label, recorded.Host, recorded.Path, identity.Host, identity.Path)
	}
	return nil
}

func insertProject(tx *sql.Tx, label string, identity repositoryIdentity) error {
	document, err := json.Marshal(projectDocument{Repository: identity})
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO records (type, label, status, created_at, updated_at, document)
		VALUES ('project', ?, 'open', strftime('%Y-%m-%dT%H:%M:%fZ'), strftime('%Y-%m-%dT%H:%M:%fZ'), ?)`,
		label, string(document))
	return err
}
