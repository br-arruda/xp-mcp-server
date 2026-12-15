package main_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestShowTextPrintsTheTextExactlyAsItIsSoThatItCanBePiped(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	content := "# Context\n\xff\xfe not UTF-8\r\nno final newline"
	writeText(t, filepath.Join(textsOf(home, "feature-a"), "1", "1.md"), content)
	writeText(t, filepath.Join(textsOf(home, "feature-a"), "1.md"), "Lessons.\n")

	for _, run := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"show", "text", "1"}, content},
		{[]string{"show", "text", "story", "1"}, content},
		{[]string{"show", "text", "iteration", "1"}, "Lessons.\n"},
	} {
		stdout, stderr, status := runBuiltXP(t, checkout, run.args...)

		if stdout != run.stdout || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.stdout)
		}
	}
}

func textsOf(home, project string) string {
	return filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", project)), "iterations")
}

func writeText(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
