package main_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func buildRelease(t *testing.T, path, version string) {
	t.Helper()
	flags := "-X main.version=" + version + " -X main.commit=1a2b3c4 -X main.date=2026-12-15T17:04:44Z"
	if output, err := exec.Command("go", "build", "-ldflags", flags, "-o", path, ".").CombinedOutput(); err != nil {
		t.Fatalf("building xp with %s: %v\n%s", flags, err, output)
	}
}

func TestAServerWhoseBinaryWasReplacedByAnotherReleaseSaysInEachAnswerAndRefusalToRestart(t *testing.T) {
	folder := t.TempDir()
	installed, next := filepath.Join(folder, "xp"), filepath.Join(folder, "xp.next")
	buildRelease(t, installed, "0.8.0")
	buildRelease(t, next, "0.9.0")
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	server := exec.Command(installed, "mcp")
	server.Dir = checkout
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: server}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	before := callTool(t, session, "read_backlog", map[string]any{})
	if err := os.Rename(next, installed); err != nil {
		t.Fatal(err)
	}
	answers := []string{
		callTool(t, session, "read_backlog", map[string]any{}),
		callTool(t, session, "read_backlog", map[string]any{}),
		callToolError(t, session, "read_item", map[string]any{"number": 99}),
	}

	if strings.Contains(before, "restart") {
		t.Errorf("before the replacement read_backlog answered %s, want no notice to restart", before)
	}
	notice := "this server runs xp 0.8.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), and " + installed +
		", which it was started from, is now xp 0.9.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z); restart the assistant to use the new one"
	for _, answer := range answers {
		if !strings.Contains(answer, notice) {
			t.Errorf("after the replacement the server answered %s, want %q in it", answer, notice)
		}
	}
}
