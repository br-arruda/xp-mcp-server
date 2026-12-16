package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const storyText = "\n## Acceptance criteria\n\nIt works.\n"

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

func TestShowTextPrintsTheTextExactlyAsItIsSoThatItCanBePiped(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	content := storyText + "\ttabs, ç\r\nno final newline"
	changeBody(t, recordPath("feature-a/it01/S001.md"), content)
	changeBody(t, recordPath("feature-a/it01/iteration.md"), "Lessons.\n")

	for _, run := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"show", "text", "1"}, content},
		{[]string{"show", "text", "story", "S001"}, content},
		{[]string{"show", "text", "iteration", "1"}, "Lessons.\n"},
	} {
		stdout, stderr, status := runBuiltXP(t, checkout, run.args...)

		if stdout != run.stdout || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.stdout)
		}
	}
}

func TestShowTextPrintsOnlyThePathOrWhatTheToolAnswersAndTakesTheTypeAfterTheFlags(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story, iteration := recordPath("feature-a/it01/S001.md"), recordPath("feature-a/it01/iteration.md")
	answer := `{
  "project": "feature-a",
  "type": "iteration",
  "number": 1,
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
		{[]string{"show", "text", "--project", "feature-a", "--path", "iteration", "it01"}, iteration + "\n", "", 0},
		{[]string{"show", "--path", "text", "story", "1"}, story + "\n", "", 0},
		{[]string{"show", "text", "--output", "json", "iteration", "1"}, answer, "", 0},
		{[]string{"show", "--output", "json", "text", "iteration", "1"}, answer, "", 0},
		{[]string{"show", "text", "--output", "yaml", "1"}, "number: 1\npath: " + story + "\nproject: feature-a\ntext: ", "", 0},
		{[]string{"show", "text", "spike", "1"}, "", "xp show: 1 is a story, not a spike\n", 1},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.HasPrefix(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || stderr != run.stderr || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

func TestShowTextRefusesThePathTogetherWithAnOutputFormat(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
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
	version := decode(t, mustRun(t, checkout, "show", "text", "--output", "json", "1"))["version"].(string)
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
