package main_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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

func TestEditTextFromAFileOrTheStandardInputReplacesTheTextOrAppendsToIt(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	story := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	iteration := filepath.Join(textsOf(home, "feature-a"), "1.md")
	source := filepath.Join(t.TempDir(), "source.md")
	writeText(t, source, "From a file.\n")
	standardInput(t, "From the standard input.\n")

	for _, run := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"edit", "text", "--from", source, "1"}, `The text of story "1" is written in ` + story + ".\n"},
		{[]string{"edit", "text", "--append", "--from", source, "story", "1"}, `The text of story "1" is written in ` + story + ".\n"},
		{[]string{"edit", "--from", "-", "text", "iteration", "1"}, `The text of iteration "1" is written in ` + iteration + ".\n"},
		{[]string{"edit", "text", "--append", "--from", source, "--output", "json", "iteration", "1"}, `{
  "project": "feature-a",
  "type": "iteration",
  "label": "1",
  "path": "` + iteration + `",
  "text": "From the standard input.\nFrom a file.\n",
  "version": "` + "4ede9306d29378cf" + `"
}
`},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != run.stdout || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.stdout)
		}
	}
	for path, want := range map[string]string{story: "From a file.\nFrom a file.\n", iteration: "From the standard input.\nFrom a file.\n"} {
		if content, err := os.ReadFile(path); err != nil || string(content) != want {
			t.Errorf("%s holds %q (%v), want %q", path, content, err, want)
		}
	}
}

func standardInput(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	writeText(t, path, content)
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdin
	os.Stdin = file
	t.Cleanup(func() {
		os.Stdin = original
		_ = file.Close()
	})
}

func TestEditTextRefusesAppendWithoutAFileToAppend(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "text", "--append", "1")

	want := "xp edit: --append adds the content of --from to the end of the text, so it needs --from\n"
	if stdout != "" || !strings.HasPrefix(stderr, want) || status != 2 {
		t.Errorf("xp edit text --append: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2", stdout, stderr, status, want)
	}
}

func TestShowPrintsWhereTheTextOfAnItemIsOnceItIsWrittenEvenWhenTheItemIsDeleted(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	standardInput(t, "Context.\n")
	runXP(t, checkout, "edit", "text", "--append", "--from", "-", "1")
	text := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations", "1", "1.md")

	stdout, stderr, status := runXP(t, checkout, "show", "1")

	want := "Story 1: Story one\nIteration: 1\nStatus: pending\nText: " + text + "\nPoints: 2\nAcceptance criteria:\n  - It works.\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp show: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	answer, _, _ := runXP(t, checkout, "show", "--output", "json", "1")
	var answered core.Item
	if err := json.Unmarshal([]byte(answer), &answered); err != nil || answered.TextPlace == nil || answered.TextPlace.Path != "iterations/1/1.md" {
		t.Errorf("xp show --output json printed %q (%v), want text_place as recorded, iterations/1/1.md", answer, err)
	}
	if path, _, _ := runXP(t, checkout, "show", "text", "--path", "1"); path != text+"\n" {
		t.Errorf("xp show text --path printed %q, want %q, the path xp show prints", path, text+"\n")
	}
	runXP(t, checkout, "delete", "1")
	if stdout, stderr, _ := runXP(t, checkout, "show", "--deleted", "1"); !strings.Contains(stdout, "\nText: "+text+"\n") {
		t.Errorf("xp show --deleted: printed %q, error output %q; want the line Text: %s", stdout, stderr, text)
	}
}

func TestShowIterationPrintsWhereItsTextIsOnceItIsWritten(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	standardInput(t, "Lessons.\n")
	runXP(t, checkout, "edit", "text", "--append", "--from", "-", "iteration", "1")
	text := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations", "1.md")

	stdout, stderr, status := runXP(t, checkout, "show", "iteration", "1")

	if !strings.Contains(stdout, "\nStatus: open\nCreated: ") || !strings.Contains(stdout, "\nText: "+text+"\n\n") || stderr != "" || status != 0 {
		t.Errorf("xp show iteration: printed %q, error output %q, exit status %d; want the line Text: %s after the dates", stdout, stderr, status, text)
	}
}

func TestEditTextFromAFileOfATextChangedMeanwhileWritesNothingAndSaysWhereTheTextIsNow(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	story := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	writeText(t, story, "Read.\n")
	source := filepath.Join(t.TempDir(), "source")
	if err := syscall.Mkfifo(source, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	cmd := exec.Command(binary, "edit", "text", "--from", source, "1")
	cmd.Dir, cmd.Stdout, cmd.Stderr = checkout, &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(source, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	writeText(t, story, "Theirs.\n")
	if _, err := writer.WriteString("Mine.\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	err = cmd.Wait()

	want := `xp edit: the text of story "1" changed since version 3f15b799424b9449 was read, and nothing was written.` +
		"\nThe text is now in " + story + ".\n"
	if err == nil || stdout.String() != "" || stderr.String() != want {
		t.Errorf("xp edit text --from: printed %q, error output %q, %v; want nothing, %q and a failure", stdout.String(), stderr.String(), err, want)
	}
}
