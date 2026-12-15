package core

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
)

type Settings struct {
	Project string        `json:"project"`
	Storage []Destination `json:"storage"`
	Version string        `json:"version"`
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
		settings, err = readStorage(tx, project)
		return err
	})
	return settings, err
}

// Only what was changed is kept, so that a project with nothing set, or written before settings
// existed, answers the defaults with no write.
func readStorage(tx *sql.Tx, project projectEntry) (Settings, error) {
	var recorded sql.NullString
	if err := tx.QueryRow(`SELECT document -> '$.storage' FROM records WHERE type = 'project'`).Scan(&recorded); err != nil {
		return Settings{}, err
	}
	stored := map[string]storedDestination{}
	if recorded.Valid {
		if err := json.Unmarshal([]byte(recorded.String), &stored); err != nil {
			return Settings{}, err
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
		return Settings{}, err
	}
	settings.Version = versionOf(content)
	return settings, nil
}
