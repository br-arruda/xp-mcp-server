package core

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type projectEntry struct {
	label      string
	status     string
	repository repositoryIdentity
	database   string
	problem    error
	incomplete bool
}

func (w Workspace) chooseProject(label string) (projectEntry, error) {
	projects, err := w.listProjects()
	if err != nil {
		return projectEntry{}, err
	}
	if label != "" {
		return findProject(projects, label, w.identity())
	}
	return onlyOpenProject(projects, w.identity())
}

func findProject(projects []projectEntry, label string, identity repositoryIdentity) (projectEntry, error) {
	for _, project := range projects {
		if project.label != label {
			continue
		}
		if project.problem != nil {
			return projectEntry{}, project.problem
		}
		if project.incomplete {
			return projectEntry{}, incompleteRecord(label)
		}
		return project, checkBelongs(label, project.repository, identity)
	}
	return projectEntry{}, fmt.Errorf("project %q does not exist in this repository", label)
}

func onlyOpenProject(projects []projectEntry, identity repositoryIdentity) (projectEntry, error) {
	var open []projectEntry
	for _, project := range projects {
		if project.problem != nil {
			return projectEntry{}, fmt.Errorf("cannot tell whether the folder %q is an open project, so none is chosen without a label: %w",
				project.label, project.problem)
		}
		if project.status == statusOpen && project.repository == identity {
			open = append(open, project)
		}
	}
	switch len(open) {
	case 0:
		return projectEntry{}, errors.New("there is no open project in this repository; create one first")
	case 1:
		return open[0], nil
	default:
		return projectEntry{}, fmt.Errorf("there is more than one open project in this repository; give the label of one of %s",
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
		project, found := readProject(entry.Name(), w.databasePath(entry.Name()))
		if found {
			projects = append(projects, project)
		}
	}
	return projects, nil
}

func readProject(folder, database string) (project projectEntry, found bool) {
	if _, err := os.Stat(database); errors.Is(err, os.ErrNotExist) {
		return projectEntry{}, false
	}
	err := readFrom(database, func(tx *sql.Tx) (err error) {
		project, found, err = queryProject(tx)
		return err
	})
	if err != nil {
		return projectEntry{label: folder, problem: fmt.Errorf("project %q cannot be read: %s: %w", folder, database, err)}, true
	}
	if found && project.label != folder {
		return projectEntry{label: folder, problem: recordOfAnotherProject(folder, project.label)}, true
	}
	project.database = database
	return project, found
}

func recordOfAnotherProject(folder, recorded string) error {
	return fmt.Errorf("the folder %q holds the record of project %q and is not a project of this repository", folder, recorded)
}

func queryProject(tx *sql.Tx) (project projectEntry, found bool, err error) {
	var hasRecords bool
	err = tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'records')`).
		Scan(&hasRecords)
	if err != nil || !hasRecords {
		return projectEntry{}, false, err
	}
	var host, path sql.NullString
	err = tx.QueryRow(`SELECT label, status, document ->> '$.repository.host', document ->> '$.repository.path'
		FROM records WHERE type = 'project'`).
		Scan(&project.label, &project.status, &host, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return projectEntry{}, false, nil
	}
	project.repository = repositoryIdentity{Host: host.String, Path: path.String}
	project.incomplete = !host.Valid || !path.Valid
	return project, err == nil, err
}
