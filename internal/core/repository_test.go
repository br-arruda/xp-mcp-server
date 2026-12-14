package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheRepositoryIsTheSameFromTheCheckoutASubdirectoryOrALinkedWorktree(t *testing.T) {
	isolateFromTheUser(t)
	checkout := newCheckout(t, "git@example.com:acme/sample.git")
	subdirectory := filepath.Join(checkout, "sub", "deeper")
	if err := os.MkdirAll(subdirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(t.TempDir(), "worktree")
	git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)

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
	isolateFromTheUser(t)

	_, err := core.FindRepository(t.TempDir())

	if err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Errorf("FindRepository() error = %v, want one saying it is not inside a git repository", err)
	}
}

func TestWithoutAnOriginTheErrorSaysSo(t *testing.T) {
	isolateFromTheUser(t)
	checkout := newCheckout(t, "")

	_, err := core.FindRepository(checkout)

	if err == nil || !strings.Contains(err.Error(), `has no remote named "origin"`) {
		t.Errorf("FindRepository() error = %v, want one saying the repository has no origin", err)
	}
}
