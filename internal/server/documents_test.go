package server_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestReadDocumentsListsTheDocumentsAndWithANameReadsOneSayingFromWhichBranch(t *testing.T) {
	session, checkout := newSessionIn(t)
	gittest.Git(t, checkout, "checkout", "--quiet", "-b", "feature-b")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "contract.md"), "# Contract\n\nThe rules.\n")

	var listed, read core.Documents
	callTool(t, session, "read_documents", map[string]any{}, &listed)
	callTool(t, session, "read_documents", map[string]any{"name": "contract"}, &read)

	gittest.WriteFile(t, filepath.Join(checkout, "docs", "decisions", "ADR-006-mail.md"), "# Mail\n")
	for _, number := range []any{6, "6", "ADR-006"} {
		var decision core.Documents
		callTool(t, session, "read_documents", map[string]any{"name": number}, &decision)
		if len(decision.Documents) != 1 || decision.Documents[0].Text != "# Mail\n" {
			t.Errorf("read_documents(%v) answered %+v, want the decision 6", number, decision)
		}
	}
	if len(listed.Documents) != 1 || listed.Documents[0].Title != "Contract" || listed.Documents[0].Text != "" || len(listed.Missing) != 2 {
		t.Errorf("read_documents answered %+v, want the contract without its text, and the two places with nothing", listed)
	}
	if len(read.Documents) != 1 || read.Documents[0].Text != "# Contract\n\nThe rules.\n" || read.Branch != "feature-b" || read.Folder == "" {
		t.Errorf("read_documents(contract) answered %+v, want its text, and the folder and the branch", read)
	}
}

func TestAProjectStartsInARepositoryWithNoRemoteAndGoesOnAfterItGetsOne(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "contract.md"), "# Contract\n")
	checkRead := func(session *mcp.ClientSession) {
		t.Helper()
		var read core.Documents
		callTool(t, session, "read_documents", map[string]any{"name": "contract"}, &read)
		if len(read.Documents) != 1 || read.Documents[0].Text != "# Contract\n" {
			t.Errorf("read_documents(contract) answered %+v, want the one of the checkout", read)
		}
	}
	session := connect(t, checkout)
	var project core.Project
	callTool(t, session, "create_project", map[string]any{"label": "notes", "organization": "acme"}, &project)
	startIterationWithAStory(t, session)
	checkRead(session)

	gittest.Git(t, checkout, "remote", "add", "origin", origin)
	session = connect(t, checkout)
	if message := callToolError(t, session, "read_documents", map[string]any{}); !strings.Contains(message, "run xp use <project>") {
		t.Errorf("read_documents after the origin came said %q, want what to run", message)
	}
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.UseProject("notes"); err != nil {
		t.Fatal(err)
	}

	checkRead(session)
	var started core.Item
	callTool(t, session, "change_item_status", map[string]any{"number": 1, "version": readItem(t, session, 1).Version, "status": "in_progress"}, &started)
	if len(started.Repositories) != 1 {
		t.Errorf("the story that started is of %v, want the repository of the origin", started.Repositories)
	}
}

func TestAfterGitInitTheSameServerCreatesTheProject(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	t.Setenv("XP_ORGANIZATION", "acme")
	folder := t.TempDir()
	session := connect(t, folder)
	arguments := map[string]any{"label": "notes"}
	if message := callToolError(t, session, "create_project", arguments); !strings.Contains(message, "run git init there first") {
		t.Errorf("create_project outside a repository said %q, want what to run", message)
	}

	gittest.Git(t, folder, "init", "--quiet")

	var project core.Project
	callTool(t, session, "create_project", arguments, &project)
	if project.Label != "notes" {
		t.Errorf("create_project answered %+v, want notes", project)
	}
}

func TestAProjectWithNoRepositoryIsCreatedWithTheYesOfThePersonAndHasItsDocumentsAmongTheRecords(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	folder, other := t.TempDir(), t.TempDir()
	session := connect(t, folder)
	arguments := map[string]any{"label": "notes", "organization": "acme"}
	if message := callToolError(t, session, "create_project", arguments); !strings.Contains(message, "ask the person") || !strings.Contains(message, "no_repository") {
		t.Errorf("create_project with no yes said %q, want it to have the person asked", message)
	}

	arguments["no_repository"] = true
	callTool(t, session, "create_project", arguments, &core.Project{})
	startIterationWithAStory(t, session)
	var settings core.Settings
	callTool(t, session, "read_settings", map[string]any{}, &settings)
	for _, place := range settings.Storage {
		if place.Storage != "local" {
			t.Errorf("read_settings answered %+v, want it among the records", place)
		}
	}
	gittest.WriteFile(t, filepath.Join(settings.Records, "docs", "project.md"), "# Notes\n")
	workspace, err := core.OpenWorkspace(other, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.UseProject("notes"); err != nil {
		t.Fatal(err)
	}

	for _, each := range []*mcp.ClientSession{session, connect(t, other)} {
		var read core.Documents
		callTool(t, each, "read_documents", map[string]any{"name": "project_document"}, &read)
		if len(read.Documents) != 1 || read.Documents[0].Text != "# Notes\n" {
			t.Errorf("read_documents answered %+v, want the one among the records", read)
		}
	}
	var started core.Item
	callTool(t, session, "change_item_status", map[string]any{"number": 1, "version": readItem(t, session, 1).Version, "status": "in_progress"}, &started)
	if len(started.Repositories) != 0 || started.Warning != "" {
		t.Errorf("the story that started is %+v, want no repository and no warning", started)
	}
}
