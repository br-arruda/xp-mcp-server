package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Settings struct {
	Project  string        `json:"project"`
	Storage  []Destination `json:"storage"`
	Language Language      `json:"language"`
	Version  string        `json:"version"`
	// Only a change of destination sets it, so that its caller cannot miss that the files stayed.
	Moved string `json:"moved,omitempty"`
}

type Destination struct {
	Artifact string `json:"artifact"`
	Storage  string `json:"storage"`
	Path     string `json:"path"`
	Resolved string `json:"resolved"`
}

type Language struct {
	Mode     string `json:"mode"`
	Language string `json:"language,omitempty"`
}

type storedDestination struct {
	Storage string `json:"storage"`
	Path    string `json:"path"`
}

const (
	storageRepository = "repository"
	storageLocal      = "local"
	itemTexts         = "item_texts"

	languageRepository = "repository"
	languageUser       = "user"
	languageFixed      = "fixed"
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
		settings, _, err = readSettings(tx, project)
		return err
	})
	return settings, err
}

type SettingsChange struct {
	Project      string
	Artifact     string
	Storage      string
	Path         string
	LanguageMode string
	Language     string
	Version      string
}

const nothingMoved = "No file was moved: what is at the old destination stays there, and a text of an item " +
	"already written there is still read and written there."

func (w Workspace) ChangeSettings(change SettingsChange) (Settings, error) {
	if err := change.refuseUnaccepted(); err != nil {
		return Settings{}, err
	}
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Settings{}, err
	}
	if change.Artifact == itemTexts {
		if err := refuseThroughAFile(project, change.Path); err != nil {
			return Settings{}, err
		}
	}
	var settings Settings
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		current, stored, err := readSettings(tx, project)
		if err != nil {
			return err
		}
		if change.Version != current.Version {
			return StaleSettings{Current: current, Read: change.Version}
		}
		if change.changesLanguage() {
			err = setInProject(tx, "$.language", Language{Mode: change.LanguageMode, Language: change.Language})
		} else {
			err = changeStorage(tx, project, current, stored, change)
		}
		if err != nil {
			return err
		}
		settings, _, err = readSettings(tx, project)
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	if !change.changesLanguage() {
		settings.Moved = nothingMoved
	}
	return settings, nil
}

func (change SettingsChange) changesLanguage() bool {
	return change.LanguageMode != "" || change.Language != ""
}

func changeStorage(tx *sql.Tx, project projectEntry, current Settings, stored map[string]storedDestination, change SettingsChange) error {
	if change.Artifact == itemTexts {
		if err := keepTextsWhereTheyAre(tx, project, current.destination(itemTexts).Path); err != nil {
			return err
		}
	}
	stored[change.Artifact] = storedDestination{Storage: change.Storage, Path: change.Path}
	return setInProject(tx, "$.storage", stored)
}

func setInProject(tx *sql.Tx, at string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE records SET updated_at = `+now+`, document = json_set(document, ?, json(?))
		WHERE type = 'project'`, at, string(content))
	return err
}

func (s Settings) destination(artifact string) Destination {
	for _, destination := range s.Storage {
		if destination.Artifact == artifact {
			return destination
		}
	}
	return Destination{}
}

// Whether the file or the folder exists is not checked, because the server never reads or writes them;
// the path of the texts of the items, which the server does write, is checked apart.
func (change SettingsChange) refuseUnaccepted() error {
	const either = "give either an artifact with its storage and its path, or the language mode, with the language when the mode is fixed"
	changesStorage := change.Artifact != "" || change.Storage != "" || change.Path != ""
	switch {
	case changesStorage && change.changesLanguage():
		return errors.New(either + ", not both")
	case change.changesLanguage():
		return change.refuseUnacceptedLanguage()
	case !changesStorage:
		return errors.New(either)
	}
	var artifacts []string
	for _, destination := range defaultStorage {
		artifacts = append(artifacts, destination.Artifact)
	}
	if !slices.Contains(artifacts, change.Artifact) {
		return fmt.Errorf("the artifact %q is not one of %s", change.Artifact, strings.Join(artifacts, ", "))
	}
	if change.Storage != storageRepository && change.Storage != storageLocal {
		return fmt.Errorf("the storage %q is neither repository nor local", change.Storage)
	}
	if change.Artifact == itemTexts && change.Storage != storageLocal {
		return fmt.Errorf("the texts of the items are kept only in the local folder of the project, because the server " +
			"never reads or writes files of the repository; give the storage local for item_texts")
	}
	if change.Path == "" {
		return fmt.Errorf("the path of artifact %q is empty; give a path relative to the root of the repository, or to the "+
			"folder of the project when the storage is local", change.Artifact)
	}
	if !filepath.IsLocal(filepath.FromSlash(change.Path)) {
		return fmt.Errorf("the path %q leaves its root; give a path relative to the root of the repository, or to the "+
			"folder of the project when the storage is local, that stays inside it", change.Path)
	}
	return nil
}

func (change SettingsChange) refuseUnacceptedLanguage() error {
	modes := []string{languageRepository, languageUser, languageFixed}
	if !slices.Contains(modes, change.LanguageMode) {
		return fmt.Errorf("the language mode %q is not one of %s", change.LanguageMode, strings.Join(modes, ", "))
	}
	if change.LanguageMode == languageFixed && change.Language == "" {
		return errors.New("the language mode fixed needs the name of the language in which the records are written")
	}
	if change.LanguageMode != languageFixed && change.Language != "" {
		return fmt.Errorf("a language is named only with the mode fixed; the mode %q takes none", change.LanguageMode)
	}
	return nil
}

// A path through a file would leave no text readable or writable under it.
func refuseThroughAFile(project projectEntry, texts string) error {
	walked := ""
	for _, part := range strings.Split(filepath.Clean(filepath.FromSlash(texts)), string(filepath.Separator)) {
		walked = filepath.Join(walked, part)
		info, err := os.Stat(filepath.Join(filepath.Dir(project.database), walked))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("the path %q of item_texts passes through %s, which is not a folder; the texts of the items need a folder",
				texts, filepath.ToSlash(walked))
		}
	}
	return nil
}

// StaleSettings keeps the current settings apart so that the command line shows them to a person as
// it prints them, rather than as JSON, as the refusal does for an assistant.
type StaleSettings struct {
	Current Settings
	Read    string
}

// The current settings go whole into the refusal so that the caller merges its change into them and
// tries again without another read.
func (e StaleSettings) Error() string {
	content, err := json.Marshal(e.Current)
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("the settings of project %q changed since version %s was read, and nothing was changed; merge your "+
		"change into the settings as they are now, below, and try again with their version:\n%s", e.Current.Project, e.Read, content)
}

// Only what was changed is kept, so that a project with nothing set, or written before settings
// existed, answers the defaults with no write.
func readSettings(tx *sql.Tx, project projectEntry) (Settings, map[string]storedDestination, error) {
	var recorded, language sql.NullString
	if err := tx.QueryRow(`SELECT document -> '$.storage', document -> '$.language' FROM records WHERE type = 'project'`).
		Scan(&recorded, &language); err != nil {
		return Settings{}, nil, err
	}
	stored := map[string]storedDestination{}
	if recorded.Valid {
		if err := json.Unmarshal([]byte(recorded.String), &stored); err != nil {
			return Settings{}, nil, err
		}
	}
	settings := Settings{Project: project.label, Language: Language{Mode: languageRepository}}
	if language.Valid {
		if err := json.Unmarshal([]byte(language.String), &settings.Language); err != nil {
			return Settings{}, nil, err
		}
	}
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
	content, err := json.Marshal(struct {
		Storage  map[string]storedDestination `json:"storage"`
		Language Language                     `json:"language"`
	}{held, settings.Language})
	if err != nil {
		return Settings{}, nil, err
	}
	settings.Version = versionOf(content)
	return settings, stored, nil
}
