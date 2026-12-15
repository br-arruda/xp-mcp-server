package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
)

type Settings struct {
	Project string        `json:"project"`
	Storage []Destination `json:"storage"`
	Version string        `json:"version"`
	// Only a change sets it, so that a caller who changes a destination cannot miss that the files stayed.
	Moved string `json:"moved,omitempty"`
}

type Destination struct {
	Artifact string `json:"artifact"`
	Storage  string `json:"storage"`
	Path     string `json:"path"`
	Resolved string `json:"resolved"`
}

type storedDestination struct {
	Storage string `json:"storage"`
	Path    string `json:"path"`
}

const (
	storageRepository = "repository"
	storageLocal      = "local"
	itemTexts         = "item_texts"
)

var defaultStorage = []Destination{
	{Artifact: "project_document", Storage: storageRepository, Path: "docs/project.md"},
	{Artifact: "decisions", Storage: storageRepository, Path: "docs/decisions/"},
	{Artifact: "contracts", Storage: storageRepository, Path: "docs/"},
	{Artifact: "spikes", Storage: storageRepository, Path: "spikes/"},
	{Artifact: itemTexts, Storage: storageLocal, Path: "iterations/"},
}

func (w Workspace) ReadSettings(label string) (Settings, error) {
	project, err := w.chooseProject(label)
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		settings, _, err = readStorage(tx, project)
		return err
	})
	return settings, err
}

type SettingsChange struct {
	Project  string
	Artifact string
	Storage  string
	Path     string
	Version  string
}

const nothingMoved = "No file was moved: what is at the old destination stays there, and a text of an item " +
	"already written there is still read and written there."

func (w Workspace) ChangeSettings(change SettingsChange) (Settings, error) {
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		current, stored, err := readStorage(tx, project)
		if err != nil {
			return err
		}
		if change.Version != current.Version {
			return staleSettings(current, change.Version)
		}
		stored[change.Artifact] = storedDestination{Storage: change.Storage, Path: change.Path}
		content, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE records SET updated_at = `+now+`, document = json_set(document, '$.storage', json(?))
			WHERE type = 'project'`, string(content)); err != nil {
			return err
		}
		settings, _, err = readStorage(tx, project)
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	settings.Moved = nothingMoved
	return settings, nil
}

// The current settings go whole into the refusal so that the caller merges its change into them and
// tries again without another read.
func staleSettings(current Settings, read string) error {
	content, err := json.Marshal(current)
	if err != nil {
		return err
	}
	return fmt.Errorf("the settings of project %q changed since version %s was read, and nothing was changed; merge your "+
		"change into the settings as they are now, below, and try again with their version:\n%s", current.Project, read, content)
}

// Only what was changed is kept, so that a project with nothing set, or written before settings
// existed, answers the defaults with no write.
func readStorage(tx *sql.Tx, project projectEntry) (Settings, map[string]storedDestination, error) {
	var recorded sql.NullString
	if err := tx.QueryRow(`SELECT document -> '$.storage' FROM records WHERE type = 'project'`).Scan(&recorded); err != nil {
		return Settings{}, nil, err
	}
	stored := map[string]storedDestination{}
	if recorded.Valid {
		if err := json.Unmarshal([]byte(recorded.String), &stored); err != nil {
			return Settings{}, nil, err
		}
	}
	settings := Settings{Project: project.label}
	held := map[string]storedDestination{}
	for _, destination := range defaultStorage {
		if set, found := stored[destination.Artifact]; found {
			destination.Storage, destination.Path = set.Storage, set.Path
		}
		destination.Resolved = destination.Path
		if destination.Storage == storageLocal {
			destination.Resolved = filepath.Join(filepath.Dir(project.database), filepath.FromSlash(destination.Path))
		}
		held[destination.Artifact] = storedDestination{Storage: destination.Storage, Path: destination.Path}
		settings.Storage = append(settings.Storage, destination)
	}
	content, err := json.Marshal(held)
	if err != nil {
		return Settings{}, nil, err
	}
	settings.Version = versionOf(content)
	return settings, stored, nil
}
