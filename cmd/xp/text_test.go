package main_test

import (
	"github.com/br-arruda/xp-mcp-server/internal/spikeos"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const storyText = "\n## Acceptance criteria\n\n- [x] It works.\n"

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The text is what is below the fields; changeBody puts another there as a person does.
func changeBody(t *testing.T, path, body string) {
	t.Helper()
	fields, _ := splitRecord(t, path)
	writeFile(t, path, fields+body)
}

func checkBody(t *testing.T, path, want string) {
	t.Helper()
	if _, body := splitRecord(t, path); body != want {
		t.Errorf("the text in %s is %q, want %q", path, body, want)
	}
}

func splitRecord(t *testing.T, path string) (fields, body string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fields, body, found := strings.Cut(string(content), "\n---\n")
	if !found {
		t.Fatalf("%s holds %q, want its fields first", path, content)
	}
	return fields + "\n---\n", body
}

func versionOfText(t *testing.T, checkout string) string {
	t.Helper()
	text, err := mustOpen(t, checkout).ReadText(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	return text.Version
}

func TestEditTextFromAFileOrTheStandardInputReplacesTheTextOrAppendsToIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story, iteration := recordPath("feature-a/it01/S001.md"), recordPath("feature-a/it01/iteration.md")
	source, more := filepath.Join(t.TempDir(), "source.md"), filepath.Join(t.TempDir(), "more.md")
	writeFile(t, source, "From a file."+storyText)
	writeFile(t, more, "\n## More\n")
	standardInput(t, "From the standard input.\n")

	for _, run := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"edit", "text", "--from", source, "1"}, "The text of story 1 is written in " + story + ".\n"},
		{[]string{"edit", "text", "--append", "--from", more, "story", "1"}, "The text of story 1 is written in " + story + ".\n"},
		{[]string{"edit", "--from", "-", "text", "iteration", "1"}, "The text of iteration 1 is written in " + iteration + ".\n"},
	} {
		if stdout := mustRun(t, checkout, run.args...); stdout != run.stdout {
			t.Errorf("xp %v: printed %q, want %q", run.args, stdout, run.stdout)
		}
	}
	answered := decode(t, mustRun(t, checkout, "edit", "text", "--append", "--from", more, "--output", "json", "iteration", "1"))
	if answered["text"] != "From the standard input.\n\n## More\n" || answered["number"] != float64(1) {
		t.Errorf("xp edit text --output json printed %v, want the text whole", answered)
	}
	checkBody(t, story, "From a file."+storyText+"\n## More\n")
	checkBody(t, iteration, "From the standard input.\n\n## More\n")
}

func standardInput(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	writeFile(t, path, content)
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
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "text", "--append", "1")

	want := "xp edit: --append adds the content of --from to the end of the text, so it needs --from\n"
	if stdout != "" || !strings.HasPrefix(stderr, want) || status != 2 {
		t.Errorf("xp edit text --append: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2", stdout, stderr, status, want)
	}
}

func TestEditTextFromAFileOfATextChangedMeanwhileWritesNothingAndSaysWhereTheTextIsNow(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/it01/S001.md")
	version := versionOfText(t, checkout)
	source := filepath.Join(t.TempDir(), "source")
	if err := spikeos.Mkfifo(source); err != nil {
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
	changeBody(t, story, storyText+"Theirs.\n")
	if _, err := writer.WriteString("Mine.\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	err = cmd.Wait()

	want := "xp edit: the text of story 1 changed since version " + version + " was read, and nothing was written." +
		"\nThe text is now in " + story + ".\n"
	if err == nil || stdout.String() != "" || stderr.String() != want {
		t.Errorf("xp edit text --from: printed %q, error output %q, %v; want nothing, %q and a failure", stdout.String(), stderr.String(), err, want)
	}
}
