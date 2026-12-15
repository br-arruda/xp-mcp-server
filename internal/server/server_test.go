package server_test

import (
	"context"
	"encoding/json"
	"reflect"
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

func TestTheCreateToolsRefuseALabelThatIsAWordOfTheCommandLineListingTheWords(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})

	for _, call := range []struct {
		tool      string
		arguments map[string]any
		label     string
	}{
		{"create_project", map[string]any{"label": "recover"}, `the project label "recover"`},
		{"create_iteration", map[string]any{"label": "open", "title": "Second"}, `the iteration label "open"`},
		{"create_story", map[string]any{"iteration": "1", "label": "stories", "title": "Named",
			"document": map[string]any{"acceptance_criteria": []any{"It works."}}}, `the story label "stories"`},
		{"create_spike", map[string]any{"iteration": "1", "label": "decisions", "title": "Named",
			"document": map[string]any{"uncertainties": []any{"Why?"}, "time_box": "1h"}}, `the spike label "decisions"`},
	} {
		message := callToolError(t, session, call.tool, call.arguments)

		want := call.label + " is a word of the command line; a label cannot be any of: mcp, backlog, list, "
		if !strings.Contains(message, want) || !strings.Contains(message, ", item_texts") {
			t.Errorf("%s error = %q, want one containing %q and the words up to item_texts", call.tool, message, want)
		}
	}
}

func TestTheCreateToolsSayThatALabelCannotBeAWordOfTheCommandLine(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	described := 0
	for _, tool := range listed.Tools {
		if !strings.HasPrefix(tool.Name, "create_") {
			continue
		}
		described++
		if want := "A label cannot be a word of the command line"; !strings.Contains(tool.Description, want) {
			t.Errorf("the description of %s is %q, want it to say %q", tool.Name, tool.Description, want)
		}
	}
	if described != 4 {
		t.Errorf("found %d create tools, want 4", described)
	}
}

type iteration struct {
	ID        int64  `json:"id"`
	Label     string `json:"label"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

func TestCreateIterationCreatesAnOpenIterationInTheOnlyOpenProjectOrInTheOneGivenByItsLabel(t *testing.T) {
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
		t.Errorf("create_iteration in the project given by its label returned %+v", second)
	}
}

type item struct {
	ID        int64          `json:"id"`
	Type      string         `json:"type"`
	Iteration string         `json:"iteration"`
	Label     string         `json:"label"`
	Title     string         `json:"title"`
	Status    string         `json:"status"`
	Position  int64          `json:"position"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
	StartedAt string         `json:"started_at"`
	StartedBy string         `json:"started_by"`
	ClosedAt  string         `json:"closed_at"`
	Document  map[string]any `json:"document"`
	Version   string         `json:"version"`
}

func TestCreateStoryCreatesAPendingStoryAfterTheOthersKeepingItsDocument(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Earlier",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}},
	}, &struct{}{})
	document := map[string]any{
		"acceptance_criteria": []any{"The story is created."},
		"points":              float64(5),
		"theme":               "Storage",
		"origin":              "Planning game",
		"risk":                map[string]any{"level": "high"},
	}

	var created item
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "14a", "title": "Later", "document": document,
	}, &created)

	want := item{
		ID: created.ID, Type: "story", Iteration: "1", Label: "14a", Title: "Later", Status: "pending",
		Position: 2, CreatedAt: created.CreatedAt, UpdatedAt: created.CreatedAt, Document: document, Version: created.Version,
	}
	if created.ID == 0 || created.CreatedAt == "" || !reflect.DeepEqual(created, want) {
		t.Errorf("create_story returned %+v, want %+v with an id and a creation date", created, want)
	}
}

func TestCreateStoryDescribesTheKnownFieldsOfTheDocument(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	var schema struct {
		Properties struct {
			Document struct {
				Properties map[string]any `json:"properties"`
			} `json:"document"`
		} `json:"properties"`
	}
	for _, tool := range listed.Tools {
		if tool.Name != "create_story" {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
	}
	for _, field := range []string{"acceptance_criteria", "points", "theme", "origin"} {
		if _, described := schema.Properties.Document.Properties[field]; !described {
			t.Errorf("the document of create_story does not describe %q: %+v", field, schema.Properties.Document)
		}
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

func TestTheServerAnnouncesTheBuildItWasGiven(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connectToBuild(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"),
		"0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)")

	info := session.InitializeResult().ServerInfo
	if info.Name != "xp" || info.Version != "0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)" {
		t.Errorf("the server announced %+v, want xp with the build it was given", info)
	}
}

func connect(t *testing.T, workingDir string) *mcp.ClientSession {
	t.Helper()
	return connectToBuild(t, workingDir, "development build")
}

func connectToBuild(t *testing.T, workingDir, build string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.New(workingDir, build).Connect(ctx, serverTransport, nil); err != nil {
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

func TestTheClientReceivesWhatTheServerKeepsWhereToStartAndThatARefusalIsARule(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	instructions := session.InitializeResult().Instructions

	for _, want := range []string{"projects, iterations, stories and spikes", "outside the checkout", "read_backlog", "refus"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("the instructions do not mention %q:\n%s", want, instructions)
		}
	}
	if lines := strings.Count(strings.TrimSpace(instructions), "\n") + 1; lines > 6 {
		t.Errorf("the instructions have %d lines, want at most 6:\n%s", lines, instructions)
	}
}
