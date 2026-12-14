package main_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

func TestWithoutASubcommandTheUsageListsTheThreeSubcommandsWithOneLineEach(t *testing.T) {
	var stdout, stderr strings.Builder
	cmd := exec.Command(binary)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 2 || stdout.Len() != 0 {
		t.Errorf("xp: error = %v, printed %q; want exit status 2 and nothing on the standard output", err, stdout.String())
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	var subcommands []string
	for _, line := range lines[1:] {
		if fields := strings.Fields(line); len(fields) > 0 {
			subcommands = append(subcommands, fields[0])
		}
	}
	if !strings.HasPrefix(lines[0], "usage: xp ") || strings.Join(subcommands, " ") != "mcp backlog status" {
		t.Errorf("xp printed %q, want the usage with one line for each of mcp, backlog and status", stderr.String())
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
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text string
	for _, content := range res.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text += part.Text
		}
	}
	if res.IsError {
		t.Fatalf("%s answered a tool error: %s", name, text)
	}
	return text
}
