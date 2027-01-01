package server_test

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const origin = "https://example.com/acme/sample.git"

func TestCreateProjectCreatesTheProjectAndReturnsIt(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))

	var project map[string]any
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &project)

	want := map[string]any{"label": "feature-a", "path": filepath.Join(home, ".local/share/xp/acme/projects/feature-a"), "default_of": project["default_of"]}
	if !reflect.DeepEqual(project, want) {
		t.Errorf("create_project returned %+v, want %+v", project, want)
	}
	refused := callToolError(t, session, "create_project", map[string]any{"label": "recover"})
	if want := `project label "recover" is a word of the command line; a label cannot be any of: mcp, backlog, list, `; !strings.Contains(refused, want) {
		t.Errorf("create_project error = %q, want one containing %q", refused, want)
	}
}

func TestCreateProjectBesideRecordsUnderAnotherHostNeedsSeparate(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	callTool(t, connect(t, checkout), "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@work-alias:acme/sample.git")
	session := connect(t, checkout)

	refused := callToolError(t, session, "create_project", map[string]any{"label": "feature-b"})
	if want := `create a project with the argument "separate" and another label`; !strings.Contains(refused, want) {
		t.Errorf("create_project error = %q, want one containing %q", refused, want)
	}
	var created core.Project
	callTool(t, session, "create_project", map[string]any{"label": "feature-b", "separate": true}, &created)
	if created.Label != "feature-b" {
		t.Errorf("create_project returned %+v, want feature-b", created)
	}
}

func TestAnOriginCorrectedAfterARefusalForItsHostIsFollowedInTheSameSession(t *testing.T) {
	for name, arguments := range map[string]map[string]any{"with no label": {}, "with its label": {"project": "feature-a"}} {
		t.Run(name, func(t *testing.T) {
			_, checkout := newSessionIn(t)
			gittest.Git(t, checkout, "remote", "set-url", "origin", "git@work-alias:acme/sample.git")
			session := connect(t, checkout)
			callToolError(t, session, "read_backlog", arguments)

			gittest.Git(t, checkout, "remote", "set-url", "origin", "git@example.com:acme/sample.git")

			var backlog core.Backlog
			callTool(t, session, "read_backlog", arguments, &backlog)
			if backlog.Project != "feature-a" {
				t.Errorf("read_backlog returned %+v, want the one of feature-a", backlog)
			}
		})
	}
}

func TestCreateIterationCreatesAnOpenIterationInTheOnlyProjectOrInTheOneGivenByItsLabel(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})

	var first, second core.Iteration
	callTool(t, session, "create_iteration", map[string]any{"title": "Walking skeleton"}, &first)
	callTool(t, session, "create_project", map[string]any{"label": "feature-b"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"project": "feature-b", "title": "Other"}, &second)

	if first.Number != 1 || first.Title != "Walking skeleton" || first.Status != "open" || first.CreatedAt == "" {
		t.Errorf("create_iteration returned %+v, want the open iteration 1 with its creation date", first)
	}
	if second.Number != 1 || second.Title != "Other" || !strings.Contains(second.Path, filepath.FromSlash("/feature-b/iterations/01.md")) {
		t.Errorf("create_iteration in the project given by its label returned %+v", second)
	}
}

func TestCreateStoryAndCreateSpikeCreatePendingItemsWithWhatWasGiven(t *testing.T) {
	session := newSession(t)

	var story, spike core.Item
	callTool(t, session, "create_story", map[string]any{
		"iteration": 1, "title": "Later", "acceptance_criteria": "- The story is created.", "points": 5, "origin": "Planning game",
	}, &story)
	callTool(t, session, "create_spike", map[string]any{
		"iteration": "it01", "title": "Driver", "uncertainties": "Is it fast?", "time_box": "2h", "origin": "Story 2",
	}, &spike)

	wantStory := core.Item{
		Project: "feature-a", Type: "story", Iteration: 1, Number: 2, Title: "Later", Status: "pending", CreatedAt: story.CreatedAt, UpdatedAt: story.CreatedAt,
		AcceptanceCriteria: "- [ ] The story is created.", Points: 5, Origin: "Planning game", Path: story.Path, Version: story.Version,
	}
	wantSpike := core.Item{
		Project: "feature-a", Type: "spike", Iteration: 1, Number: 3, Title: "Driver", Status: "pending", CreatedAt: spike.CreatedAt, UpdatedAt: spike.CreatedAt,
		Uncertainties: "Is it fast?", TimeBox: "2h", Origin: "Story 2", Path: spike.Path, Version: spike.Version,
	}
	if !reflect.DeepEqual(story, wantStory) || !reflect.DeepEqual(spike, wantSpike) || story.Version == "" {
		t.Errorf("created %+v and %+v, want %+v and %+v", story, spike, wantStory, wantSpike)
	}
}

func TestEveryArgumentIsDescribedAndANumberIsTakenAsANumberOrAsText(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	listed, err := connect(t, gittest.NewCheckout(t, origin)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]struct {
				Type        any    `json:"type"`
				Description string `json:"description"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		for name, argument := range schema.Properties {
			if argument.Description == "" {
				t.Errorf("%s does not describe the argument %q", tool.Name, name)
			}
			isNumber := slices.Contains([]string{"number", "iteration"}, name) || tool.Name == "read_documents" && name == "name"
			if isNumber != reflect.DeepEqual(argument.Type, []any{"integer", "string"}) {
				t.Errorf("%s takes %q as %v", tool.Name, name, argument.Type)
			}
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

func TestTheServerAnnouncesTheBuildItWasGivenAndSaysItInItsInstructions(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connectToBuild(t, gittest.NewCheckout(t, origin),
		"0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)")

	info := session.InitializeResult().ServerInfo
	if info.Name != "xp" || info.Version != "0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)" {
		t.Errorf("the server announced %+v, want xp with the build it was given", info)
	}
	instructions, want := session.InitializeResult().Instructions, "Version of this server: 0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), which writes the records up to model 6. "
	if !strings.HasPrefix(instructions, want) {
		t.Errorf("the instructions are %q, want them to start with %q", instructions, want)
	}
}

// It has the project feature-a, with iteration 1 and the story 1 in it.
func newSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	session, _ := newSessionIn(t)
	return session
}

func newSessionIn(t *testing.T) (session *mcp.ClientSession, checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	session = connect(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	return session, checkout
}

func startIterationWithAStory(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "Only", "acceptance_criteria": "- [x] It works."}, &struct{}{})
}

func readItem(t *testing.T, session *mcp.ClientSession, number any) core.Item {
	t.Helper()
	var read core.Item
	callTool(t, session, "read_item", map[string]any{"number": number}, &read)
	return read
}

func connect(t *testing.T, workingDir string) *mcp.ClientSession {
	t.Helper()
	return connectToBuild(t, workingDir, "development build")
}

func connectToBuild(t *testing.T, workingDir, build string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	here, there := net.Pipe()
	serves := server.New(workingDir, build)
	served, err := serves.Connect(ctx, serves.Over(here, here), nil)
	if err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: there, Writer: there}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
		// The server forgets what it told after the client has the answer.
		_ = served.Wait()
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
	session := connect(t, gittest.NewCheckout(t, origin))

	instructions := session.InitializeResult().Instructions

	for _, want := range []string{"stories, spikes and bugs", "git repository for each organization, outside the checkout", "read_backlog", "refus", "problems"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("the instructions do not mention %q:\n%s", want, instructions)
		}
	}
	if lines := strings.Count(strings.TrimSpace(instructions), "\n") + 1; lines > 6 {
		t.Errorf("the instructions have %d lines, want at most 6:\n%s", lines, instructions)
	}
}
