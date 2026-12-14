package core_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The tests must not read the user's git configuration nor write to the user's local folder.
func isolateFromTheUser(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "xdg-data"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	return home
}

func newCheckout(t *testing.T, origin string) string {
	t.Helper()
	checkout := filepath.Join(t.TempDir(), "checkout")
	git(t, "", "init", "--quiet", checkout)
	git(t, checkout, "-c", "user.name=test", "-c", "user.email=test@example.com",
		"commit", "--quiet", "--allow-empty", "--message", "start")
	if origin != "" {
		git(t, checkout, "remote", "add", "origin", origin)
	}
	return checkout
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}
