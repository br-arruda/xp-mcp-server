package workflow_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestThePlaceOfTrialIsAllInsideTheCloneAndGoesAwayWhole(t *testing.T) {
	clone, home := t.TempDir(), t.TempDir()
	copyTheCheckout(t, clone)
	write(t, filepath.Join(clone, ".mcp.json"), `{"mcpServers": {"another": {"command": "another"}}}`)
	before := filesIn(t, clone)
	// go keeps its caches in the home, as in every build. The one of the person has what was already built, and the
	// folder of the clone, another in each run, would make go build it all again.
	for _, cache := range []string{"GOCACHE", "GOMODCACHE"} {
		folder, err := standin.Go("env", cache).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(cache, strings.TrimSpace(string(folder)))
	}
	t.Setenv("GOFLAGS", os.Getenv("GOFLAGS")+" -trimpath")
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "CODEX_HOME"} {
		t.Setenv(name, home)
	}

	output(t, clone, "nu", "scripts/dev.nu", "install")

	// go counts its own use in the home, in every command.
	written := slices.DeleteFunc(filesIn(t, home), func(file string) bool { return strings.Contains(file, "go/telemetry/") })
	if len(written) != 0 {
		t.Errorf("the home has %q, want nothing", written)
	}
	made := filesIn(t, clone)
	for _, file := range []string{
		".claude/skills/xp-dev/SKILL.md", ".claude/skills/xp-dev-backlog/SKILL.md", ".claude/agents/xp-dev-writer.md",
		".agents/skills/xp-dev/SKILL.md", ".codex/agents/xp-dev-reviewer.toml", ".codex/config.toml",
		"bin/dev/home/.config/xp/config.toml",
	} {
		if !slices.Contains(made, file) {
			t.Errorf("the clone has no %s", file)
		}
	}
	agent, err := os.ReadFile(filepath.Join(clone, ".claude", "agents", "xp-dev-writer.md"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(agent), "mcp__xp-dev__*")
	servers, err := os.ReadFile(filepath.Join(clone, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(servers), `"another"`, `"xp-dev"`)

	output(t, clone, "nu", "scripts/dev.nu", "remove")

	if after := filesIn(t, clone); !slices.Equal(after, before) {
		t.Errorf("after it was taken away the clone has %q, want %q", after, before)
	}
}

func copyTheCheckout(t *testing.T, to string) {
	t.Helper()
	root := filepath.Join("..", "..")
	for file := range strings.SplitSeq(output(t, root, "git", "ls-files", "--cached", "--others", "--exclude-standard"), "\n") {
		content, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(to, file), string(content))
	}
}

func output(t *testing.T, folder, program string, args ...string) string {
	t.Helper()
	command := exec.Command(program, args...)
	command.Dir = folder
	var failed strings.Builder
	command.Stderr = &failed
	said, err := command.Output()
	if err != nil {
		t.Fatalf("%s %q: %v\n%s%s", program, args, err, said, failed.String())
	}
	return strings.TrimSpace(string(said))
}

func filesIn(t *testing.T, folder string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			file, _ := filepath.Rel(folder, path)
			files = append(files, filepath.ToSlash(file))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
