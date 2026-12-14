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
