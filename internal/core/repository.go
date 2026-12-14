package core

import (
	"os/exec"
	"strings"
)

func FindRepository(workingDir string) (Repository, error) {
	topLevel, err := runGit(workingDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Repository{}, err
	}
	origin, err := runGit(topLevel, "remote", "get-url", "origin")
	if err != nil {
		return Repository{}, err
	}
	return ParseOrigin(origin)
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.Output()
	return strings.TrimSpace(string(output)), err
}
