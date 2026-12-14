package core

import (
	"errors"
	"os"
)

type Workspace struct {
	home       string
	repository Repository
}

func OpenWorkspace(workingDir string) (Workspace, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return Workspace{}, errors.New("HOME is not set")
	}
	repository, err := FindRepository(workingDir)
	if err != nil {
		return Workspace{}, err
	}
	return Workspace{home: home, repository: repository}, nil
}

func (w Workspace) projectsFolder() (string, error) {
	if w.home == "" {
		return "", errors.New("the workspace was not opened with OpenWorkspace")
	}
	return repositoryFolder(w.home, w.repository.Organization, w.repository.Name), nil
}

func (w Workspace) databasePath(project string) string {
	return DatabasePath(w.home, w.repository.Organization, w.repository.Name, project)
}
