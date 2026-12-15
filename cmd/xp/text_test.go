package main_test

import (
	"os"
	"path/filepath"
	"strings"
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

func TestShowTextPrintsOnlyThePathOrWhatTheToolAnswersAndTakesTheTypeAfterTheFlags(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "text", "Named text")
	story := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	iteration := filepath.Join(textsOf(home, "feature-a"), "1.md")
	writeText(t, story, "Results.\n")
	answer := `{
  "project": "feature-a",
  "type": "iteration",
  "label": "1",
  "path": "` + iteration + `",
  "text": "",
  "version": "e3b0c44298fc1c14"
}
`

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"show", "text", "--path", "1"}, story + "\n", "", 0},
		{[]string{"show", "text", "--project", "feature-a", "--path", "iteration", "1"}, iteration + "\n", "", 0},
		{[]string{"show", "--path", "text", "story", "1"}, story + "\n", "", 0},
		{[]string{"show", "text", "--output", "json", "iteration", "1"}, answer, "", 0},
		{[]string{"show", "--output", "json", "text", "iteration", "1"}, answer, "", 0},
		{[]string{"show", "text", "--output", "yaml", "1"}, "label: '1'\npath: " + story +
			"\nproject: feature-a\ntext: |\n  Results.\ntype: story\nversion: f612a1379caaadc0\n", "", 0},
		{[]string{"show", "text", "spike", "1"}, "", `xp show: "1" is a story, not a spike` + "\n", 1},
		{[]string{"show", "text"}, "Story text: Named text\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.HasPrefix(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || stderr != run.stderr || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

func TestShowTextPathPrintsThePathWithoutReadingTheFile(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	directory := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	unreadable := filepath.Join(textsOf(home, "feature-a"), "1.md")
	writeText(t, unreadable, "Lessons.\n")
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}

	for _, run := range []struct {
		args []string
		path string
	}{
		{[]string{"show", "text", "--path", "1"}, directory},
		{[]string{"show", "text", "--path", "iteration", "1"}, unreadable},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != run.path+"\n" || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.path+"\n")
		}
	}
}

func TestShowTextRefusesThePathTogetherWithAnOutputFormat(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	for _, args := range [][]string{
		{"show", "text", "--path", "--output", "json", "1"},
		{"show", "--output", "text", "text", "--path", "1"},
	} {
		stdout, stderr, status := runXP(t, checkout, args...)

		want := "xp show: --path prints only the path, so it takes no --output\n"
		if stdout != "" || !strings.HasPrefix(stderr, want) || status != 2 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q and 2", args, stdout, stderr, status, want)
		}
	}
}
