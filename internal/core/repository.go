package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/program"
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

// NoRepository is of a folder that is in no git repository, so that no records are found from it.
type NoRepository struct{ folder string }

func (n NoRepository) Error() string { return n.folder + " is not inside a git repository" }

func FindRepository(workingDir string) (Repository, error) {
	found, err := findCheckout(workingDir)
	return found.repository, err
}

type checkout struct {
	folder     string
	gitDir     string
	repository Repository
	// Why the repository has no name, when it has none.
	unnamed string
	// Why the folder is no checkout, when findFolder answered one that is not.
	outside error
}

// findFolder answers also a folder in no git repository, which has a default of its own. Its links are followed, as git
// does, so that it is the same folder once a repository is there.
func findFolder(workingDir string) (checkout, error) {
	found, err := findCheckout(workingDir)
	if _, isOutside := errors.AsType[NoRepository](err); !isOutside {
		return found, err
	}
	folder, failed := filepath.EvalSymlinks(workingDir)
	return checkout{folder: folder, outside: err}, failed
}

func findCheckout(workingDir string) (checkout, error) {
	places, err := runGit(workingDir, "rev-parse", "--show-toplevel", "--absolute-git-dir")
	var failure gitFailure
	if errors.As(err, &failure) && strings.Contains(failure.message, "not a git repository") {
		return checkout{}, NoRepository{workingDir}
	}
	if err != nil {
		return checkout{}, err
	}
	topLevel, gitDir, _ := strings.Cut(places, "\n")
	found := checkout{folder: filepath.FromSlash(topLevel), gitDir: filepath.FromSlash(strings.TrimSpace(gitDir))}
	origin, err := runGit(topLevel, "remote", "get-url", "origin")
	if errors.As(err, &failure) && failure.exitCode == gitExitNoSuchRemote {
		found.unnamed = fmt.Sprintf(`the git repository at %s has no remote named "origin"`, found.folder)
		return found, nil
	}
	if err != nil {
		return checkout{}, err
	}
	if isFolder(origin) {
		found.unnamed = fmt.Sprintf(`the remote "origin" of the git repository at %s is a folder of this machine`, found.folder)
		return found, nil
	}
	found.repository, err = ParseOrigin(origin)
	return found, err
}

// The messages of git are read to tell its failures apart, so they must not be translated. A commit that a partial
// clone does not have is not brought: xp uses no network for the code.
func runGit(dir string, args ...string) (string, error) {
	cmd := program.Command(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_NO_LAZY_FETCH=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return "", gitFailure{args: args, exitCode: exitError.ExitCode(), message: strings.TrimSpace(stderr.String())}
	}
	if err != nil {
		return "", gitstore.Explain(err)
	}
	return strings.TrimSpace(string(output)), nil
}
