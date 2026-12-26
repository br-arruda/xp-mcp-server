//go:build unix

// Windows keeps no mode that refuses a write in a folder; only a list of access, of the system, does.

package config_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAFolderThatCannotBeWrittenIsToldWithWhatToWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	home := gittest.IsolateOnANewHost(t)
	folder := filepath.Dir(writeConfig(t, filepath.Join(home, ".config"), "# mine\n"))
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	err := config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, nil)

	said := filepath.Join(folder, "config.toml") + ` could not be changed, and the system says "permission denied", so nothing was written; try again once it can be changed`
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), byXP(`git = "/new/git"`, "/new/git")) || !strings.Contains(err.Error(), said) {
		t.Errorf("KeepPrograms() error = %v, want what to write by hand", err)
	}
}
