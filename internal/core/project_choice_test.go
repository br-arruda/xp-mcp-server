package core_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestWithNoProjectTheErrorSaysToCreateOne(t *testing.T) {
	home := isolateFromTheUser(t)
	workspace := openWorkspace(t, newCheckout(t, "https://example.com/acme/sample.git"))

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), "create one") {
		t.Errorf("CreateIteration() error = %v, want one saying to create a project", err)
	}
	assertNothingUnder(t, home)
}

func TestWithMoreThanOneOpenProjectAndNoNameTheOpenOnesAreListed(t *testing.T) {
	home := isolateFromTheUser(t)
	workspace := openWorkspace(t, newCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-b")
	createProject(t, workspace, "feature-a")

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), `"feature-a", "feature-b"`) {
		t.Errorf("CreateIteration() error = %v, want one listing the open projects", err)
	}
	for _, project := range []string{"feature-a", "feature-b"} {
		database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", project, "xp.db")
		if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
			t.Errorf("iterations of %s = %+v, want none", project, stored)
		}
	}
}

func TestANamedProjectIsUsedEvenWithOthersOpen(t *testing.T) {
	home := isolateFromTheUser(t)
	workspace := openWorkspace(t, newCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createProject(t, workspace, "feature-b")

	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-b", Label: "1", Title: "First"}); err != nil {
		t.Fatalf("CreateIteration() error = %v", err)
	}

	for project, want := range map[string]int{"feature-a": 0, "feature-b": 1} {
		database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", project, "xp.db")
		if stored := storedRecords(t, database, "iteration"); len(stored) != want {
			t.Errorf("iterations of %s = %+v, want %d", project, stored, want)
		}
	}
}

func TestAProjectNameThatDoesNotExistIsRefused(t *testing.T) {
	home := isolateFromTheUser(t)
	workspace := openWorkspace(t, newCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	_, err := workspace.CreateIteration(core.NewIteration{Project: "feature-z", Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), `project "feature-z" does not exist`) {
		t.Errorf("CreateIteration() error = %v, want one saying project \"feature-z\" does not exist", err)
	}
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
		t.Errorf("iterations of feature-a = %+v, want none", stored)
	}
}
