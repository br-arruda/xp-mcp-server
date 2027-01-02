package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEveryToolTakesTheOrganizationOfTheCall(t *testing.T) {
	checkout := checkoutWithProjects(t)
	listed, err := connect(t, checkout).ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		schema, _ := tool.InputSchema.(map[string]any)
		properties, _ := schema["properties"].(map[string]any)
		if properties["organization"] == nil {
			t.Errorf("%s takes %v, want also the organization", tool.Name, properties)
		}
	}
}

func TestACallThatNamesAnotherOrganizationIsOfItAloneAndTheSessionStaysInItsProject(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a")
	session := connect(t, checkout)
	if refusal := callToolError(t, session, "create_project", map[string]any{"organization": "beta", "label": "lost"}); !strings.Contains(refusal, `this checkout is of the organization "acme"`) {
		t.Errorf("create_project in beta = %q, want that the checkout is of acme", refusal)
	}
	ofBeta := connect(t, gittest.NewCheckout(t, "https://example.com/beta/shop.git"))
	for _, label := range []string{"feature-a", "feature-b"} {
		callTool(t, ofBeta, "create_project", map[string]any{"label": label}, &struct{}{})
	}
	written := func(organization string) int {
		entries, _ := os.ReadDir(filepath.Join(gittest.Home(), ".local/share/xp", organization, "projects/feature-a/iterations"))
		return len(entries)
	}
	if got := projectWritten(t, session, nil); got != "feature-a" || written("acme") != 1 {
		t.Errorf("create_iteration wrote in %q, want the only project of the organization of the checkout", got)
	}

	if refusal := callToolError(t, session, "create_iteration", map[string]any{"organization": "beta", "title": "Lost"}); !strings.Contains(refusal, `"feature-a", "feature-b"`) {
		t.Errorf("create_iteration in beta = %q, want that the project of the session is not taken there", refusal)
	}
	if got := projectWritten(t, session, map[string]any{"organization": "beta", "project": "feature-a"}); got != "feature-a" || written("beta") != 1 || written("acme") != 1 {
		t.Errorf("create_iteration wrote in %q, want the project of the call, in beta", got)
	}
	projectWritten(t, session, nil)
	if written("beta") != 1 || written("acme") != 2 {
		t.Errorf("there are %d iterations in beta and %d in acme, want the session still in acme", written("beta"), written("acme"))
	}
}

func TestADefaultOrganizationThatChangesTakesNoSessionToAnother(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	config := filepath.Join(home, ".config/xp/config.toml")
	folder := t.TempDir()
	for _, organization := range []string{"acme", "beta"} {
		callTool(t, connect(t, gittest.NewCheckout(t, "https://example.com/"+organization+"/shop.git")), "create_project", map[string]any{"label": "shop"}, &struct{}{})
	}
	session := connect(t, folder)
	if refusal := callToolError(t, session, "read_backlog", map[string]any{"project": "shop"}); !strings.Contains(refusal, `the argument "organization"`) {
		t.Errorf("read_backlog with no organization = %q, want the argument that says it", refusal)
	}
	t.Setenv("XP_PROJECT", "shop")
	gittest.WriteFile(t, config, "default-organization = \"acme\"\n"+gittest.Programs(t))
	first := projectWritten(t, session, nil)
	gittest.WriteFile(t, config, "default-organization = \"beta\"\n"+gittest.Programs(t))

	projectWritten(t, session, nil)

	if entries, err := os.ReadDir(filepath.Join(home, ".local/share/xp/acme/projects/shop/iterations")); err != nil || len(entries) != 2 {
		t.Errorf("after %q the project of acme has %v (%v), want the two iterations there", first, entries, err)
	}
}

func TestAProjectIsCreatedInTheOrganizationOfTheSessionAlsoAfterTheDefaultOfTheFolderIsGone(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	callTool(t, connect(t, gittest.NewCheckout(t, "https://example.com/beta/shop.git")), "create_project", map[string]any{"label": "shop"}, &struct{}{})
	session := connect(t, t.TempDir())
	callTool(t, session, "create_project", map[string]any{"label": "notes", "organization": "acme", "no_repository": true}, &struct{}{})
	projectWritten(t, session, nil)
	clearDefaults(t)

	callTool(t, session, "create_project", map[string]any{"label": "study", "no_repository": true}, &struct{}{})

	if _, err := os.Stat(filepath.Join(home, ".local/share/xp/acme/projects/study/project.md")); err != nil {
		t.Errorf("the project is not in the organization of the session: %v", err)
	}
}
