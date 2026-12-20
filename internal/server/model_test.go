package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestRecordsOfALaterModelAreReadWithANoticeOnceAndEveryToolThatWritesIsRefused(t *testing.T) {
	session := newSession(t)
	root := filepath.Join(os.Getenv("HOME"), ".local", "share", "xp")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "3\nxp 0.10.0\n")
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	var first, second struct {
		Notices []string `json:"model_notices"`
	}

	callTool(t, session, "read_backlog", map[string]any{}, &first)
	callTool(t, session, "read_backlog", map[string]any{}, &second)
	refusal := callToolError(t, session, "create_story", map[string]any{"iteration": 1, "title": "More", "acceptance_criteria": "- a"})

	if len(first.Notices) != 1 || !strings.Contains(first.Notices[0], "are of model 3") || len(second.Notices) > 0 {
		t.Errorf("the notices are %q and then %q, want one about the model, and no more", first.Notices, second.Notices)
	}
	for _, part := range []string{"are of model 3", "writes only up to model 2", "install xp 0.10.0 or a later release"} {
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal is %q, want %q in it", refusal, part)
		}
	}
}
