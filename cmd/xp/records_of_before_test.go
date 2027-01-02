package main_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestRecordsOfBeforeTheModelByOrganizationAreRefusedByEveryCommandBeforeAnythingChanges(t *testing.T) {
	commit := func(t *testing.T, root string) {
		t.Helper()
		gittest.Git(t, root, "init", "--quiet")
		gittest.Git(t, root, "add", ".")
		gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "of before")
	}
	for name, c := range map[string]struct {
		hasRemote, isConfirmed bool
		make                   func(t *testing.T, root string)
	}{
		"a clone, with no remote": {isConfirmed: true, make: func(t *testing.T, root string) {
			mustWrite(t, filepath.Join(root, "xp-model"), "5\nxp 0.25.0\n")
			commit(t, root)
		}},
		"a clone, with a remote":         {hasRemote: true, isConfirmed: true, make: commit},
		"only the file of the model":     {isConfirmed: true, make: func(t *testing.T, root string) { mustWrite(t, filepath.Join(root, "xp-model"), "5\n") }},
		"a clone, with no git confirmed": {make: commit},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			root, remote := filepath.Join(home, ".local", "share", "xp"), filepath.Join(t.TempDir(), "records.git")
			gittest.Git(t, "", "init", "--quiet", "--bare", remote)
			config := "default-organization = \"acme\"\n"
			if c.hasRemote {
				config += "[organizations.acme]\nremote = '" + remote + "'\n"
			}
			if c.isConfirmed {
				config += gittest.Programs(t)
			}
			mustWrite(t, filepath.Join(home, ".config", "xp", "config.toml"), config)
			mustWrite(t, filepath.Join(root, "acme", "sample", "website", "project.md"), "---\nrepository: example.com/acme/sample\n---\n")
			c.make(t, root)
			checkout := gittest.NewCheckout(t, origin)
			before, sent := gittest.EveryFile(t, home), gittest.EveryFile(t, remote)

			for _, args := range [][]string{
				{"backlog"}, {"backlog"}, {"show", "1"}, {"list", "projects"}, {"sync"}, {"use", "website"}, {"create", "iteration", "First"},
				{"create", "project", "website"}, {"status", "1", "in_progress"}, {"setup", "--only", "hooks", "--decline-hooks"},
			} {
				printed, refused, status := runXP(t, checkout, args...)

				if printed != "" || status != 1 || !strings.Contains(refused, "the records in "+root+" are of before the model by organization") ||
					!strings.Contains(refused, "move that folder away") || !strings.Contains(refused, "the scripts of the release v0.27.0 of xp") {
					t.Errorf("xp %v: printed %q, error output %q, exit status %d; want the refusal alone and 1", args, printed, refused, status)
				}
				if !maps.Equal(gittest.EveryFile(t, home), before) || !maps.Equal(gittest.EveryFile(t, remote), sent) {
					t.Fatalf("xp %v changed the home or the remote", args)
				}
			}
			mustRun(t, checkout, "setup", "--only", "skill")
			mustRun(t, checkout, "--version")
			mustRun(t, checkout, "backlog", "--help")
		})
	}
}
