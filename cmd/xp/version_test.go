package main_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestABinaryBuiltWithTheLinkerFlagsGoReleaserSetsSaysThatReleaseAndItsServerAndItsSkillSayTheSame(t *testing.T) {
	released := filepath.Join(t.TempDir(), standin.Named("xp"))
	flags := "-X main.version=0.3.0 -X main.commit=1a2b3c4 -X main.date=2026-12-15T17:04:44Z"
	if output, err := exec.Command("go", "build", "-ldflags", flags, "-o", released, ".").CombinedOutput(); err != nil {
		t.Fatalf("building xp with %s: %v\n%s", flags, err, output)
	}

	output, err := exec.Command(released, "--version").Output()

	if want := "xp 0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), which writes the records up to model 2\n"; err != nil || string(output) != want {
		t.Errorf("xp --version: error = %v, printed %q; want %q", err, output, want)
	}

	assertTheServerAndTheSkillSay(t, released, "0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)")
}

func TestABinaryBuiltWithoutLinkerFlagsSaysItIsADevelopmentBuildOfThisCommitAndItsServerAndItsSkillSayTheSame(t *testing.T) {
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Skipf("the source has no git information, so the build has no commit to say: %v", err)
	}

	output, err := exec.Command(binary, "--version").Output()

	description := strings.TrimPrefix(strings.TrimSuffix(string(output), ", which writes the records up to model 2\n"), "xp ")
	commit := "development build (commit " + strings.TrimSpace(string(head))
	if err != nil || (description != commit+", tree clean)" && description != commit+", tree modified)") {
		t.Errorf("xp --version: error = %v, printed %q; want xp %s, tree clean or tree modified)", err, output, commit)
	}
	assertTheServerAndTheSkillSay(t, binary, description)
}

func assertTheServerAndTheSkillSay(t *testing.T, built, description string) {
	t.Helper()
	server := startedServer(t, built)
	if server.ServerInfo.Version != description {
		t.Errorf("xp mcp announced the version %q, want %q", server.ServerInfo.Version, description)
	}
	if want := "Version of this server: " + description + ", which writes the records up to model 2. "; !strings.HasPrefix(server.Instructions, want) {
		t.Errorf("the instructions of xp mcp are %q, want them to start with %q", server.Instructions, want)
	}

	home := gittest.IsolateOnANewHost(t)
	if output, err := exec.Command(built, "setup", "--only", "skill").CombinedOutput(); err != nil {
		t.Fatalf("xp setup --only skill: %v\n%s", err, output)
	}
	skill, err := os.ReadFile(filepath.Join(home, ".agents", "skills", "xp", "SKILL.md"))
	if want := "\nVersion of this skill: " + description + ". "; err != nil || !strings.Contains(string(skill), want) {
		t.Errorf("the installed skill (%v) does not say %q:\n%.1200s", err, want, skill)
	}
}

func startedServer(t *testing.T, built string) *mcp.InitializeResult {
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
	return session.InitializeResult()
}
