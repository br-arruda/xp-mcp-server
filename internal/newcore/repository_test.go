package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	core "github.com/br-arruda/xp-mcp-server/internal/newcore"
)

func TestTheRepositoryIsTheSameFromTheCheckoutASubdirectoryOrALinkedWorktree(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "git@example.com:acme/sample.git")
	subdirectory := filepath.Join(checkout, "sub", "deeper")
	if err := os.MkdirAll(subdirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)

	want := core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}
	for _, dir := range []string{checkout, subdirectory, worktree} {
		got, err := core.FindRepository(dir)
		if err != nil {
			t.Errorf("FindRepository(%q) error = %v", dir, err)
			continue
		}
		if got != want {
			t.Errorf("FindRepository(%q) = %+v, want %+v", dir, got, want)
		}
	}
}

func TestOutsideAGitRepositoryTheErrorSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)

	_, err := core.FindRepository(t.TempDir())

	if err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Errorf("FindRepository() error = %v, want one saying it is not inside a git repository", err)
	}
}

func TestWithoutAnOriginTheErrorSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "")

	_, err := core.FindRepository(checkout)

	if err == nil || !strings.Contains(err.Error(), `has no remote named "origin"`) {
		t.Errorf("FindRepository() error = %v, want one saying the repository has no origin", err)
	}
}

func TestAnyOtherFailureOfGitReachesTheCallerWithTheMessageOfGit(t *testing.T) {
	for name, broken := range map[string]struct{ config, want string }{
		"while finding the repository": {config: "[core\n", want: "bad config line"},
		"while reading the origin":     {config: "[remote \"origin\"]\n\turl\n", want: "missing value for 'remote.origin.url'"},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, "")
			config, err := os.OpenFile(filepath.Join(checkout, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := config.WriteString(broken.config); err != nil {
				t.Fatal(err)
			}
			if err := config.Close(); err != nil {
				t.Fatal(err)
			}

			_, err = core.FindRepository(checkout)

			if err == nil || !strings.Contains(err.Error(), broken.want) ||
				strings.Contains(err.Error(), "not inside a git repository") || strings.Contains(err.Error(), "no remote named") {
				t.Errorf("FindRepository() error = %v, want the message of git containing %q", err, broken.want)
			}
		})
	}
}
