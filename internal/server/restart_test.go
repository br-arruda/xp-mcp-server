package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/deprecation"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/server"
)

func standInOf(t *testing.T, path, build string) {
	t.Helper()
	next := path + ".next"
	if err := os.WriteFile(next, []byte("#!/bin/sh\necho \"xp "+build+", which writes the records up to model 2\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
}

func TestARefusalBeforeTheRepositoryIsFoundStillSaysToRestartAndThatTheToolGoesAway(t *testing.T) {
	server.ToolsGoingAway["read_item"] = deprecation.GoingAway{What: "read_item", InPlaceOf: "read_text", RemovedIn: "0.10.0"}
	t.Cleanup(func() { delete(server.ToolsGoingAway, "read_item") })
	gittest.IsolateFromTheUser(t)
	started := filepath.Join(t.TempDir(), "xp")
	standInOf(t, started, "0.8.0")
	program.WatchSelf(started, "0.8.0")
	// A path that is gone gives no notice to the tests that come after.
	t.Cleanup(func() { program.WatchSelf(filepath.Join(t.TempDir(), "gone"), "0.8.0") })
	session := connect(t, t.TempDir())

	standInOf(t, started, "0.9.0")
	refusal := callToolError(t, session, "read_item", map[string]any{"number": 1})
	// create_project refuses a word of the command line before it looks for the repository.
	early := callToolError(t, session, "create_project", map[string]any{"label": "backlog"})

	for _, part := range []string{"not inside a git repository", "is now xp 0.9.0; restart the assistant", "read_item goes away in xp 0.10.0"} {
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal is %q, want %q in it", refusal, part)
		}
	}
	if !strings.Contains(early, "is now xp 0.9.0; restart the assistant") {
		t.Errorf("the refusal of create_project is %q, want the notice to restart in it", early)
	}
}
