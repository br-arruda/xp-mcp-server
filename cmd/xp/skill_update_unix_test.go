//go:build unix

package main_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Windows refuses to move a folder with a file that is open, so a command that looked into the folder that another run
// is installing would stop that run. Who opens a named pipe to read waits for a writer, and none comes here.
func TestACommandOpensNoFileOfAFolderThatAnotherRunIsInstalling(t *testing.T) {
	_, newer := twoReleases(t)
	home := gittest.IsolateOnANewHost(t)
	for _, folder := range []string{".xp-backlog.installing-by-xp", ".xp-backlog.replaced-by-xp"} {
		unfinished := filepath.Join(home, ".agents", "skills", folder)
		mustWrite(t, filepath.Join(unfinished, ".installed-by-xp"), "0.8.0\n")
		if err := syscall.Mkfifo(filepath.Join(unfinished, "SKILL.md"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	limited, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(limited, newer, "list", "projects")
	command.Dir = t.TempDir()

	_ = command.Run()

	if limited.Err() != nil {
		t.Error("xp list projects waited to read a file of a folder that another run is installing")
	}
}
