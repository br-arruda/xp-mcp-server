package core_test

import (
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheBacklogHoldsTheOpenIterationsInTheOrderTheyWereCreated(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Created first"})
	closed := createIteration(t, workspace, core.NewIteration{Label: "1", Title: "Closed"})
	createIteration(t, workspace, core.NewIteration{Label: "0", Title: "Created last"})
	setStatus(t, filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db"), closed.ID, "closed")

	backlog := readBacklog(t, workspace, "")

	var labels []string
	for _, iteration := range backlog.Iterations {
		labels = append(labels, iteration.Label+" "+iteration.Title)
	}
	if len(labels) != 2 || labels[0] != "2 Created first" || labels[1] != "0 Created last" {
		t.Errorf("iterations of the backlog = %q, want 2 then 0, without the closed one", labels)
	}
}

func TestTheBacklogOfAProjectWithoutIterationsIsAnEmptyList(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	backlog := readBacklog(t, workspace, "feature-a")

	if backlog.Iterations == nil || len(backlog.Iterations) != 0 {
		t.Errorf("iterations of the backlog = %#v, want an empty list", backlog.Iterations)
	}
}

func readBacklog(t *testing.T, workspace core.Workspace, project string) core.Backlog {
	t.Helper()
	backlog, err := workspace.ReadBacklog(project)
	if err != nil {
		t.Fatalf("ReadBacklog() error = %v", err)
	}
	return backlog
}
