package gitstore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// InstallHooks downloads first, so that a failure of the network leaves no hook that would stop the commits of the
// person.
func (s Store) InstallHooks() error {
	if err := s.DownloadHooks(); err != nil {
		return err
	}
	return s.preCommit("install")
}

// DownloadHooks uses the network, so it is for who holds no lock.
func (s Store) DownloadHooks() error { return s.preCommit("install-hooks") }

func (s Store) preCommit(command string) error {
	cmd := program.Command(context.Background(), program.PreCommit, command)
	cmd.Dir, cmd.Env = s.root, ofThePerson()
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pre-commit %s failed: %w\n%s", command, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// HasHooksFile answers whether there is a configuration that says which hooks there are.
func (s Store) HasHooksFile() bool {
	_, err := os.Stat(filepath.Join(s.root, hooksFile))
	return err == nil
}

func (s Store) HasHooks() bool {
	_, err := os.Stat(s.git("hooks", "pre-commit"))
	return err == nil
}
