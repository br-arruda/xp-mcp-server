package core_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnIterationIsCreatedOpenInTheOnlyOpenProject(t *testing.T) {
	home := isolateFromTheUser(t)
	workspace := openWorkspace(t, newCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	iteration, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "Walking skeleton"})
	if err != nil {
		t.Fatalf("CreateIteration() error = %v", err)
	}

	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	stored := storedRecords(t, database, "iteration")
	want := core.Iteration{ID: stored[0].ID, Label: "1", Title: "Walking skeleton", Status: "open", CreatedAt: stored[0].CreatedAt}
	if len(stored) != 1 || iteration != want || stored[0].Title != want.Title || stored[0].Status != want.Status {
		t.Errorf("CreateIteration() = %+v, stored %+v, want %+v", iteration, stored, want)
	}
	if _, err := time.Parse(time.RFC3339Nano, iteration.CreatedAt); err != nil {
		t.Errorf("created at %q is not a date: %v", iteration.CreatedAt, err)
	}
}

func createProject(t *testing.T, workspace core.Workspace, label string) {
	t.Helper()
	if _, err := workspace.CreateProject(label); err != nil {
		t.Fatal(err)
	}
}
