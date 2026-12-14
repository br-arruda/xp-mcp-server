package core_test

import (
	"os"
	"path/filepath"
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
