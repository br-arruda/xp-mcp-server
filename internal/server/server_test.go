package server_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCreateProjectCreatesTheProjectAndReturnsIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	var project struct {
		ID        int64  `json:"id"`
		Label     string `json:"label"`
		Status    string `json:"status"`
		CreatedAt string `json:"created_at"`
	}
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &project)

	if project.ID == 0 || project.Label != "feature-a" || project.Status != "open" || project.CreatedAt == "" {
		t.Errorf("create_project returned %+v, want the open project feature-a with its id and creation date", project)
	}
}

type iteration struct {
	ID        int64  `json:"id"`
	Label     string `json:"label"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

func TestCreateIterationCreatesAnOpenIterationInTheOnlyOpenProjectOrInTheNamedOne(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})

	var first, second iteration
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "Walking skeleton"}, &first)
	callTool(t, session, "create_project", map[string]any{"label": "feature-b"}, &struct{}{})
	callTool(t, session, "create_iteration",
		map[string]any{"project": "feature-b", "label": "1", "title": "Other"}, &second)

	if first.ID == 0 || first.Label != "1" || first.Title != "Walking skeleton" || first.Status != "open" || first.CreatedAt == "" {
		t.Errorf("create_iteration returned %+v, want the open iteration 1 with its id and creation date", first)
	}
	if second.Title != "Other" || second.Status != "open" {
		t.Errorf("create_iteration in the named project returned %+v", second)
	}
}

func TestWhenTheRepositoryCannotBeFoundTheToolsSayWhatIsMissing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, ""))

	message := callToolError(t, session, "create_project", map[string]any{"label": "feature-a"})

	if !strings.Contains(message, `has no remote named "origin"`) {
		t.Errorf("create_project error = %q, want one saying the repository has no origin", message)
	}
}

func connect(t *testing.T, workingDir string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.New(workingDir).Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	return session
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any, result any) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("%s answered a tool error: %s", name, text(res))
	}
	structured, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(structured, result); err != nil {
		t.Fatalf("%s returned %s: %v", name, structured, err)
	}
}

func callToolError(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) string {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s failed in the protocol instead of answering a tool error: %v", name, err)
	}
	if !res.IsError {
		t.Fatalf("%s succeeded with %s, want a tool error", name, text(res))
	}
	return text(res)
}

func text(res *mcp.CallToolResult) string {
	var all string
	for _, content := range res.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			all += text.Text
		}
	}
	return all
}
