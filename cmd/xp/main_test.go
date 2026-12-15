package main_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var binary string

func TestMain(m *testing.M) {
	os.Exit(runWithBuiltBinary(m))
}

func runWithBuiltBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "xp-binary")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	binary = filepath.Join(dir, "xp")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building xp: %v\n%s", err, output)
		return 1
	}
	return m.Run()
}

func TestWithoutACommandTheUsageShowsTheGrammarAndListsTheCommandsByVerbWithOneLineEach(t *testing.T) {
	var stdout, stderr strings.Builder
	cmd := exec.Command(binary)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 2 || stdout.Len() != 0 {
		t.Errorf("xp: error = %v, printed %q; want exit status 2 and nothing on the standard output", err, stdout.String())
	}
	blocks := strings.Split(strings.TrimSpace(stderr.String()), "\n\n")
	if len(blocks) != 4 {
		t.Fatalf("xp printed %q, want the usage, the grammar, the commands and how to see the flags of one", stderr.String())
	}
	var commands []string
	for _, line := range strings.Split(blocks[2], "\n") {
		commands = append(commands, strings.Join(strings.Fields(strings.SplitN(line, "  ", 3)[1]), " "))
	}
	want := "mcp|backlog|list projects|list iterations|list items|stories|spikes|show [story|spike]|show iteration|show text [story|spike|iteration]|show settings|" +
		"create project|create iteration|create story|create spike|edit [story|spike]|edit text [story|spike|iteration]|edit settings|move [story|spike]|" +
		"status [story|spike]|close iteration|delete [story|spike]|recover [story|spike]"
	if blocks[0] != "usage: xp <verb> [type] [flags] <label>" || !strings.Contains(blocks[1], "type may be left out") ||
		strings.Join(commands, "|") != want || !strings.Contains(blocks[3], "xp <verb> [type] --help") {
		t.Errorf("xp printed %q, want the grammar first, one line for each of %s by verb, and how to see the flags of one", stderr.String(), want)
	}
}

func TestServersStartedInTheCheckoutAndInALinkedWorktreeAnswerForTheSameProjects(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)

	inCheckout := startServer(t, checkout)
	callTool(t, inCheckout, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, inCheckout, "create_iteration", map[string]any{"label": "1", "title": "First"})
	inWorktree := startServer(t, worktree)
	story := callTool(t, inWorktree, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "From the worktree",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}},
	})

	if !strings.Contains(story, `"status":"pending"`) || !strings.Contains(story, `"title":"From the worktree"`) {
		t.Errorf("create_story from the worktree returned %s, want the pending story", story)
	}
}

func startServer(t *testing.T, workingDir string) *mcp.ClientSession {
	t.Helper()
	cmd := exec.Command(binary, "mcp")
	cmd.Dir = workingDir
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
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

func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) string {
	t.Helper()
	text, isError := answerOf(t, session, name, arguments)
	if isError {
		t.Fatalf("%s answered a tool error: %s", name, text)
	}
	return text
}

func callToolError(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) string {
	t.Helper()
	text, isError := answerOf(t, session, name, arguments)
	if !isError {
		t.Fatalf("%s succeeded with %s, want a tool error", name, text)
	}
	return text
}

func answerOf(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) (text string, isError bool) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for _, content := range res.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text += part.Text
		}
	}
	return text, res.IsError
}

func TestAStoryTakenFromCreationToDoneThroughTheServerShowsTheSameStateInXPBacklog(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"})
	created := decode(t, callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Journey",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}, "points": 2},
	}))

	pending := decode(t, callTool(t, session, "read_backlog", map[string]any{}))
	started := decode(t, callTool(t, session, "change_item_status",
		map[string]any{"label": "1", "version": created["version"], "status": "in_progress"}))
	done := decode(t, callTool(t, session, "change_item_status",
		map[string]any{"label": "1", "version": started["version"], "status": "done"}))
	closed := decode(t, callTool(t, session, "read_backlog", map[string]any{}))
	read := decode(t, callTool(t, session, "read_item", map[string]any{"label": "1"}))
	printed, stderr, status := runBuiltXP(t, checkout, "backlog")

	wantPending := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{map[string]any{
		"label": "1", "title": "First", "done_items": float64(0), "discarded_items": float64(0),
		"items": []any{map[string]any{"type": "story", "label": "1", "title": "Journey", "status": "pending", "points": float64(2)}},
	}}}
	if !reflect.DeepEqual(pending, wantPending) {
		t.Errorf("read_backlog before the start returned %v, want %v", pending, wantPending)
	}
	if started["status"] != "in_progress" || started["started_at"] == nil {
		t.Errorf("change_item_status to in_progress returned %v, want it started", started)
	}
	if done["status"] != "done" || done["started_at"] != started["started_at"] || done["closed_at"] == nil {
		t.Errorf("change_item_status to done returned %v, want it done, keeping its start date", done)
	}
	wantClosed := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{map[string]any{
		"label": "1", "title": "First", "done_items": float64(1), "discarded_items": float64(0), "items": []any{},
	}}}
	if !reflect.DeepEqual(closed, wantClosed) {
		t.Errorf("read_backlog after the story is done returned %v, want %v", closed, wantClosed)
	}
	if !reflect.DeepEqual(read, done) {
		t.Errorf("read_item returned %v, want %v", read, done)
	}
	if want := "Project feature-a\n\nIteration 1: First\n  1 done, 0 discarded\n\nClosed iterations: 0\n"; printed != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog printed %q, error output %q, exit status %d; want %q, nothing and 0", printed, stderr, status, want)
	}
}

func TestAToolThatReadAnItemBeforeAPersonEditedItIsRefusedWithTheCurrentItemAndKeepsBothChangesWithItsVersion(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Before",
		"document": map[string]any{"acceptance_criteria": []any{"It works."}, "points": 2},
	})
	read := decode(t, callTool(t, session, "read_item", map[string]any{"label": "1"}))
	if _, stderr, status := runXP(t, checkout, "edit", "--points", "5", "1"); status != 0 {
		t.Fatalf("xp edit: error output %q, exit status %d", stderr, status)
	}

	refusal := callToolError(t, session, "change_item", map[string]any{"label": "1", "version": read["version"], "title": "After"})
	_, carried, found := strings.Cut(refusal, ":\n")
	if !found {
		t.Fatalf("change_item with the version read before the edit error = %q, want it to carry the current story", refusal)
	}
	current := decode(t, carried)
	changed := decode(t, callTool(t, session, "change_item", map[string]any{"label": "1", "version": current["version"], "title": "After"}))

	if current["version"] == read["version"] || current["title"] != "Before" || current["document"].(map[string]any)["points"] != float64(5) {
		t.Errorf("change_item refused carrying %v, want the story with the points the person gave", current)
	}
	if changed["title"] != "After" || changed["document"].(map[string]any)["points"] != float64(5) {
		t.Errorf("change_item with the version the refusal carried returned %v, want the new title and the points the person gave", changed)
	}
}

func TestAToolReadingAnItemDeletedAtTheCommandLineAnswersOnlyThatItsLabelIsOfADeletedItem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "1", "title": "Unwanted", "document": map[string]any{"acceptance_criteria": []any{"It works."}},
	})
	if _, stderr, status := runXP(t, checkout, "delete", "1"); status != 0 {
		t.Fatalf("xp delete: error output %q, exit status %d", stderr, status)
	}

	refusal := callToolError(t, session, "read_item", map[string]any{"label": "1"})

	want := `"1" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`
	if refusal != want {
		t.Errorf("read_item of a story deleted at the command line error = %q, want only %q", refusal, want)
	}
}

func decode(t *testing.T, text string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decoding %s: %v", text, err)
	}
	return decoded
}
