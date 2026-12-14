package core

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

var errGitRefused = errors.New("git refused")

func FindRepository(workingDir string) (Repository, error) {
	topLevel, err := runGit(workingDir, "rev-parse", "--show-toplevel")
	if errors.Is(err, errGitRefused) {
		return Repository{}, fmt.Errorf("%s is not inside a git repository", workingDir)
	}
	if err != nil {
		return Repository{}, err
	}
	origin, err := runGit(topLevel, "remote", "get-url", "origin")
	if errors.Is(err, errGitRefused) {
		return Repository{}, fmt.Errorf(`the git repository at %s has no remote named "origin"`, topLevel)
	}
	if err != nil {
		return Repository{}, err
	}
	return ParseOrigin(origin)
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.Output()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return "", errGitRefused
	}
	if err != nil {
		return "", fmt.Errorf("running git: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}
