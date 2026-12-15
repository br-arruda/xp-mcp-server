package core

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type gitFailure struct {
	args     []string
	exitCode int
	message  string
}

func (f gitFailure) Error() string {
	return fmt.Sprintf("git %s failed: %s", strings.Join(f.args, " "), f.message)
}

const gitExitNoSuchRemote = 2

func FindRepository(workingDir string) (Repository, error) {
	repository, _, err := findCheckout(workingDir)
	return repository, err
}

// The root is that of the checkout the working directory is in, a linked worktree included, while the
// repository is the same for all of them.
func findCheckout(workingDir string) (repository Repository, root string, err error) {
	topLevel, err := runGit(workingDir, "rev-parse", "--show-toplevel")
	var failure gitFailure
	if errors.As(err, &failure) && strings.Contains(failure.message, "not a git repository") {
		return Repository{}, "", fmt.Errorf("%s is not inside a git repository", workingDir)
	}
	if err != nil {
		return Repository{}, "", err
	}
	origin, err := runGit(topLevel, "remote", "get-url", "origin")
	if errors.As(err, &failure) && failure.exitCode == gitExitNoSuchRemote {
		return Repository{}, "", fmt.Errorf(`the git repository at %s has no remote named "origin"`, topLevel)
	}
	if err != nil {
		return Repository{}, "", err
	}
	repository, err = ParseOrigin(origin)
	return repository, topLevel, err
}

// The messages of git are read to tell its failures apart, so they must not be translated.
func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return "", gitFailure{args: args, exitCode: exitError.ExitCode(), message: strings.TrimSpace(stderr.String())}
	}
	if err != nil {
		return "", fmt.Errorf("running git: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}
