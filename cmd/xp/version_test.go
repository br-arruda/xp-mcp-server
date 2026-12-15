package main_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestABinaryBuiltWithTheLinkerFlagsGoReleaserSetsSaysThatReleaseAndItsServerAnnouncesIt(t *testing.T) {
	released := filepath.Join(t.TempDir(), "xp")
	flags := "-X main.version=0.3.0 -X main.commit=1a2b3c4 -X main.date=2026-12-15T17:04:44Z"
	if output, err := exec.Command("go", "build", "-ldflags", flags, "-o", released, ".").CombinedOutput(); err != nil {
		t.Fatalf("building xp with %s: %v\n%s", flags, err, output)
	}

	output, err := exec.Command(released, "--version").Output()

	if want := "xp 0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)\n"; err != nil || string(output) != want {
		t.Errorf("xp --version: error = %v, printed %q; want %q", err, output, want)
	}

	gittest.IsolateFromTheUser(t)
	server := exec.Command(released, "mcp")
	server.Dir = gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: server}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	if want := "0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)"; session.InitializeResult().ServerInfo.Version != want {
		t.Errorf("xp mcp announced %+v, want the version %q", session.InitializeResult().ServerInfo, want)
	}
}
