package core_test

import (
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAWorkspaceNotOpenedWithOpenWorkspaceWritesNowhere(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workingDir := t.TempDir()
	t.Chdir(workingDir)
	var workspace core.Workspace

	_, projectErr := workspace.CreateProject("feature-a")
	_, iterationErr := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})
	_, storyErr := workspace.CreateStory(core.NewStory{Iteration: "1", Label: "1", Title: "Only", Document: criteria()})

	for operation, err := range map[string]error{
		"CreateProject": projectErr, "CreateIteration": iterationErr, "CreateStory": storyErr,
	} {
		if err == nil || !strings.Contains(err.Error(), "not opened") {
			t.Errorf("%s() error = %v, want one saying the workspace was not opened", operation, err)
		}
	}
	if entries, err := os.ReadDir(workingDir); err != nil || len(entries) != 0 {
		t.Errorf("the working directory holds %v (%v), want nothing", entries, err)
	}
	assertNothingUnder(t, home)
}
