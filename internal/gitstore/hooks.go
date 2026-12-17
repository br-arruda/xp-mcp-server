package gitstore

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// InstallHooks downloads first, so that a failure of the network leaves no hook that would stop the commits of the
// person.
func (s Store) InstallHooks() error {
	for _, command := range []string{"install-hooks", "install"} {
		cmd := program.Command(context.Background(), program.PreCommit, command)
		cmd.Dir, cmd.Env = s.root, ofThePerson()
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("pre-commit %s failed: %w\n%s", command, err, strings.TrimSpace(string(output)))
		}
	}
	return nil
}

func (s Store) HasHooks() bool {
	_, err := os.Stat(s.git("hooks", "pre-commit"))
	return err == nil
}
