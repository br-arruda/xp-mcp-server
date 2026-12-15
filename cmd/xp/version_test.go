package main_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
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

	if announced, want := announcedVersion(t, released), "0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)"; announced != want {
		t.Errorf("xp mcp announced the version %q, want %q", announced, want)
	}
}

func TestABinaryBuiltWithoutLinkerFlagsSaysItIsADevelopmentBuildOfThisCommitAndItsServerAnnouncesIt(t *testing.T) {
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Skipf("the source has no git information, so the build has no commit to say: %v", err)
	}

	output, err := exec.Command(binary, "--version").Output()

	description := strings.TrimPrefix(strings.TrimSuffix(string(output), "\n"), "xp ")
	commit := "development build (commit " + strings.TrimSpace(string(head))
	if err != nil || (description != commit+", tree clean)" && description != commit+", tree modified)") {
		t.Errorf("xp --version: error = %v, printed %q; want xp %s, tree clean or tree modified)", err, output, commit)
	}
	if announced := announcedVersion(t, binary); announced != description {
		t.Errorf("xp mcp announced the version %q, want %q, what xp --version says", announced, description)
	}
}

func announcedVersion(t *testing.T, built string) string {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	server := exec.Command(built, "mcp")
	server.Dir = gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: server}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	return session.InitializeResult().ServerInfo.Version
}
