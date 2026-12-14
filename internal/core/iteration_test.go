package core_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAnIterationIsCreatedOpenInTheOnlyOpenProject(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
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

func TestAnIterationLabelRepeatedInTheSameProjectIsRefused(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "Second"})

	if err == nil || !strings.Contains(err.Error(), `iteration "1" already exists`) {
		t.Errorf("CreateIteration() error = %v, want one saying iteration \"1\" already exists", err)
	}
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 1 || stored[0].Title != "First" {
		t.Errorf("stored iterations = %+v, want only the first", stored)
	}
}

func createIteration(t *testing.T, workspace core.Workspace, request core.NewIteration) core.Iteration {
	t.Helper()
	iteration, err := workspace.CreateIteration(request)
	if err != nil {
		t.Fatal(err)
	}
	return iteration
}

func createProject(t *testing.T, workspace core.Workspace, label string) {
	t.Helper()
	if _, err := workspace.CreateProject(label); err != nil {
		t.Fatal(err)
	}
}
