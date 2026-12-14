package core

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type projectEntry struct {
	label      string
	status     string
	repository repositoryIdentity
	database   string
}

func (w Workspace) chooseProject(name string) (projectEntry, error) {
	projects, err := w.listProjects()
	if err != nil {
		return projectEntry{}, err
	}
	if name != "" {
		return findProject(projects, name, w.identity())
	}
	return onlyOpenProject(projects, w.identity())
}

func findProject(projects []projectEntry, name string, identity repositoryIdentity) (projectEntry, error) {
	for _, project := range projects {
		if project.label == name {
			return project, checkBelongs(name, project.repository, identity)
		}
	}
	return projectEntry{}, fmt.Errorf("project %q does not exist in this repository", name)
}

func onlyOpenProject(projects []projectEntry, identity repositoryIdentity) (projectEntry, error) {
	var open []projectEntry
	for _, project := range projects {
		if project.status == "open" && project.repository == identity {
			open = append(open, project)
		}
	}
	switch len(open) {
	case 0:
		return projectEntry{}, errors.New("there is no open project in this repository; create one first")
	case 1:
		return open[0], nil
	default:
		return projectEntry{}, fmt.Errorf("there is more than one open project in this repository; name one of %s",
			quotedLabels(open))
	}
}

func quotedLabels(projects []projectEntry) string {
	labels := make([]string, len(projects))
	for i, project := range projects {
		labels[i] = strconv.Quote(project.label)
	}
	return strings.Join(labels, ", ")
}

func (w Workspace) listProjects() ([]projectEntry, error) {
	folder, err := w.projectsFolder()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var projects []projectEntry
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		project, found, err := readProject(filepath.Join(folder, entry.Name(), databaseFile))
		if err != nil {
			return nil, err
		}
		if found {
			projects = append(projects, project)
		}
	}
	return projects, nil
}

func readProject(database string) (project projectEntry, found bool, err error) {
	if _, err := os.Stat(database); errors.Is(err, os.ErrNotExist) {
		return projectEntry{}, false, nil
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database, RawQuery: "mode=ro"}).String())
	if err != nil {
		return projectEntry{}, false, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	project, found, err = queryProject(db)
	if err != nil {
		return projectEntry{}, false, fmt.Errorf("reading the project in %s: %w", database, err)
	}
	project.database = database
	return project, found, nil
}

func queryProject(db *sql.DB) (project projectEntry, found bool, err error) {
	var hasRecords bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'records')`).
		Scan(&hasRecords)
	if err != nil || !hasRecords {
		return projectEntry{}, false, err
	}
	err = db.QueryRow(`SELECT label, status, document ->> '$.repository.host', document ->> '$.repository.path'
		FROM records WHERE type = 'project'`).
		Scan(&project.label, &project.status, &project.repository.Host, &project.repository.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return projectEntry{}, false, nil
	}
	return project, err == nil, err
}
