package server_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestRecordsOfALaterModelAreReadWithANoticeOnceAndEveryToolThatWritesIsRefused(t *testing.T) {
	session := newSession(t)
	root := filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "7\nxp 0.10.0\n")
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	var first, second struct {
		Notices []string `json:"model_notices"`
	}

	callTool(t, session, "read_backlog", map[string]any{}, &first)
	callTool(t, session, "read_backlog", map[string]any{}, &second)
	refusal := callToolError(t, session, "create_story", map[string]any{"iteration": 1, "title": "More", "acceptance_criteria": "- a"})

	if len(first.Notices) != 1 || !strings.Contains(first.Notices[0], "are of model 7") || len(second.Notices) > 0 {
		t.Errorf("the notices are %q and then %q, want one about the model, and no more", first.Notices, second.Notices)
	}
	for _, part := range []string{"are of model 7", "writes only up to model 6", "install xp 0.10.0 or a later release"} {
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal is %q, want %q in it", refusal, part)
		}
	}
}

func TestRecordsOfAModelOfBeforeAreRefusedByEveryToolEachTime(t *testing.T) {
	session := newSession(t)
	root := filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "5\nxp 0.23.0\n")
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "of before")

	for _, tool := range []string{"read_backlog", "read_backlog", "read_iterations", "read_item", "read_settings"} {
		given := map[string]any{}
		if tool == "read_item" {
			given["number"] = 1
		}
		if refusal := callToolError(t, session, tool, given); !strings.Contains(refusal, "are of model 5, which this xp does not read") || !strings.Contains(refusal, "scripts/passage.nu") {
			t.Errorf("%s: the refusal is %q, want the model and the script", tool, refusal)
		}
	}
}
