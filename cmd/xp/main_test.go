package main_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var binary string

func TestMain(m *testing.M) {
	os.Exit(standin.During(func() int { return runWithBuiltBinary(m) }))
}

// A test that reaches the editor without setting its own fails at once instead of opening the
// person's, and whatever any test leaves in the temporary directory goes with the run.
func runWithBuiltBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "xp-test-run")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	editor, stop, err := standin.OutsideATest(filepath.Join(dir, "editor"), standin.Fail("a test reached the editor without setting its own\n", 97))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stop()
	temporary := filepath.Join(dir, "tmp")
	if err := os.Mkdir(temporary, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	// VISUAL comes before EDITOR, and would be the editor of the person, as XP_PROJECT would be their project.
	if err := errors.Join(os.Unsetenv("VISUAL"), os.Unsetenv("XP_PROJECT"), os.Setenv("EDITOR", editor), os.Setenv("TMPDIR", temporary)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	binary = filepath.Join(dir, standin.Named("xp"))
	if output, err := standin.Go("build", "-o", binary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building xp: %v\n%s", err, output)
		return 1
	}
	return m.Run()
}

func TestWithoutACommandTheUsageShowsTheGrammarAndListsTheCommandsByVerbWithOneLineEach(t *testing.T) {
	var stdout, stderr strings.Builder
	cmd := exec.Command(binary)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 2 || stdout.Len() != 0 {
		t.Errorf("xp: error = %v, printed %q; want exit status 2 and nothing on the standard output", err, stdout.String())
	}
	blocks := strings.Split(strings.TrimSpace(stderr.String()), "\n\n")
	if len(blocks) != 4 {
		t.Fatalf("xp printed %q, want the usage, the grammar, the commands and how to see the flags of one", stderr.String())
	}
	var commands []string
	for _, line := range strings.Split(blocks[2], "\n") {
		commands = append(commands, strings.Join(strings.Fields(strings.SplitN(line, "  ", 3)[1]), " "))
	}
	want := "mcp|backlog|check|check decisions|list projects|list iterations|list items|stories|spikes|bugs|list criteria|list documents|search|show [story|spike|bug]|show iteration|show document|show settings|" +
		"create project|create iteration|create story|create spike|create bug|edit [story|spike|bug]|edit text [story|spike|bug|iteration]|edit iteration|edit project|edit settings|edit themes|move [story|spike|bug]|" +
		"status [story|spike|bug]|close iteration|delete [story|spike|bug]|recover [story|spike|bug]|sync|use|setup"
	if blocks[0] != "usage: xp <verb> [type] [flags] <number>" || !strings.Contains(blocks[1], "type may be left out") ||
		strings.Join(commands, "|") != want || !strings.Contains(blocks[3], "xp <verb> [type] --help") {
		t.Errorf("xp printed %q, want the grammar first, one line for each of %s by verb, and how to see the flags of one", stderr.String(), want)
	}
}

func TestServersStartedInTheCheckoutAndInALinkedWorktreeAnswerForTheSameProjects(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)

	inCheckout := startServer(t, checkout)
	callTool(t, inCheckout, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, inCheckout, "create_iteration", map[string]any{"title": "First"})
	inWorktree := startServer(t, worktree)
	story := callTool(t, inWorktree, "create_story", map[string]any{
		"iteration": "1", "title": "From the worktree",
		"acceptance_criteria": "- [x] It works.",
	})

	if !strings.Contains(story, `"status":"pending"`) || !strings.Contains(story, `"title":"From the worktree"`) {
		t.Errorf("create_story from the worktree returned %s, want the pending story", story)
	}
}

func startServer(t *testing.T, workingDir string) *mcp.ClientSession {
	t.Helper()
	cmd := exec.Command(binary, "mcp")
	cmd.Dir = workingDir
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	return session
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) string {
	t.Helper()
	text, isError := answerOf(t, session, name, arguments)
	if isError {
		t.Fatalf("%s answered a tool error: %s", name, text)
	}
	return text
}

func callToolError(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) string {
	t.Helper()
	text, isError := answerOf(t, session, name, arguments)
	if !isError {
		t.Fatalf("%s succeeded with %s, want a tool error", name, text)
	}
	return text
}

func answerOf(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) (text string, isError bool) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for _, content := range res.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text += part.Text
		}
	}
	return text, res.IsError
}

func TestAStoryTakenFromCreationToDoneThroughTheServerShowsTheSameStateInXPBacklog(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"})
	created := decode(t, callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "title": "Journey",
		"acceptance_criteria": "- [x] It works.", "points": 2,
	}))

	pending := decode(t, callTool(t, session, "read_backlog", map[string]any{}))
	started := decode(t, callTool(t, session, "change_item_status",
		map[string]any{"number": 1, "version": created["version"], "status": "in_progress"}))
	done := decode(t, callTool(t, session, "change_item_status",
		map[string]any{"number": 1, "version": started["version"], "status": "done", "decisions": "none", "result": "It is kept."}))
	closed := decode(t, callTool(t, session, "read_backlog", map[string]any{}))
	read := decode(t, callTool(t, session, "read_item", map[string]any{"number": 1}))
	printed, stderr, status := runBuiltXP(t, checkout, "backlog")

	wantPending := map[string]any{"project": "feature-a", "next": float64(1), "iterations": []any{map[string]any{
		"number": float64(1), "title": "First", "done_items": float64(0), "points": float64(2), "points_done": float64(0), "items_without_estimate": float64(0),
		"ready": []any{map[string]any{"number": float64(1), "title": "Journey", "points": float64(2)}},
	}}}
	if !reflect.DeepEqual(pending, wantPending) {
		t.Errorf("read_backlog before the start returned %v, want %v", pending, wantPending)
	}
	if started["status"] != "in_progress" || started["started_at"] == nil {
		t.Errorf("change_item_status to in_progress returned %v, want it started", started)
	}
	if done["status"] != "done" || done["started_at"] != started["started_at"] || done["closed_at"] == nil {
		t.Errorf("change_item_status to done returned %v, want it done, keeping its start date", done)
	}
	wantClosed := map[string]any{"project": "feature-a", "iterations": []any{map[string]any{
		"number": float64(1), "title": "First", "done_items": float64(1), "points": float64(2), "points_done": float64(2), "items_without_estimate": float64(0),
	}}}
	if !reflect.DeepEqual(closed, wantClosed) {
		t.Errorf("read_backlog after the story is done returned %v, want %v", closed, wantClosed)
	}
	if !reflect.DeepEqual(read, done) {
		t.Errorf("read_item returned %v, want %v", read, done)
	}
	if want := "# Project feature-a\n\n## Iteration 1: First\n\n1 of 1 done, 2 of 2 points done\n"; printed != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog printed %q, error output %q, exit status %d; want %q, nothing and 0", printed, stderr, status, want)
	}
}

func TestAToolThatReadAnItemBeforeAPersonEditedItIsRefusedWithTheCurrentItemAndKeepsBothChangesWithItsVersion(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "title": "Before",
		"acceptance_criteria": "- [x] It works.", "points": 2,
	})
	read := decode(t, callTool(t, session, "read_item", map[string]any{"number": 1}))
	if _, stderr, status := runXP(t, checkout, "edit", "--points", "5", "1"); status != 0 {
		t.Fatalf("xp edit: error output %q, exit status %d", stderr, status)
	}

	refusal := callToolError(t, session, "change_item", map[string]any{"number": 1, "version": read["version"], "title": "After"})
	_, carried, found := strings.Cut(refusal, ":\n")
	if !found {
		t.Fatalf("change_item with the version read before the edit error = %q, want it to carry the current story", refusal)
	}
	current := decode(t, carried)
	changed := decode(t, callTool(t, session, "change_item", map[string]any{"number": 1, "version": current["version"], "title": "After"}))

	if current["version"] == read["version"] || current["title"] != "Before" || current["points"] != float64(5) {
		t.Errorf("change_item refused carrying %v, want the story with the points the person gave", current)
	}
	if changed["title"] != "After" || changed["points"] != float64(5) {
		t.Errorf("change_item with the version the refusal carried returned %v, want the new title and the points the person gave", changed)
	}
}

func TestAToolReadingAnItemDeletedAtTheCommandLineAnswersOnlyThatItsNumberIsOfADeletedItem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	session := startServer(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"})
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "title": "Unwanted", "acceptance_criteria": "- [x] It works.",
	})
	if _, stderr, status := runXP(t, checkout, "delete", "1"); status != 0 {
		t.Fatalf("xp delete: error output %q, exit status %d", stderr, status)
	}

	refusal := callToolError(t, session, "read_item", map[string]any{"number": 1})

	want := `1 is the number of a deleted story, spike or bug; only a person recovers it, at the command line, with "xp recover"`
	if refusal != want {
		t.Errorf("read_item of a story deleted at the command line error = %q, want only %q", refusal, want)
	}
}

func decode(t *testing.T, text string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("decoding %s: %v", text, err)
	}
	return decoded
}

func TestAnAssistantWhoseTextAPersonChangedAtTheCommandLineIsRefusedWithItAndWritesTheMerge(t *testing.T) {
	for _, journey := range []struct {
		name, recordType, file, before string
		byPerson                       func(t *testing.T) []string
	}{
		{"a story edited in the editor", "story", "S001.md", storyText, func(t *testing.T) []string {
			standInEditor(t, adds(t, "", "Person.\n"))
			return []string{"edit", "text", "story", "1"}
		}},
		{"an iteration edited from a file", "iteration", "iteration.md", "", func(t *testing.T) []string {
			source := filepath.Join(t.TempDir(), "source.md")
			writeFile(t, source, "Person.\n")
			return []string{"edit", "text", "--from", source, "iteration", "1"}
		}},
	} {
		t.Run(journey.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			session := startServer(t, checkout)
			record := map[string]any{"type": journey.recordType, "number": 1}
			read := decode(t, callTool(t, session, "read_text", record))
			if _, stderr, status := runBuiltXP(t, checkout, journey.byPerson(t)...); status != 0 {
				t.Fatalf("xp edit text: error output %q, exit status %d", stderr, status)
			}

			refusal := callToolError(t, session, "change_text", withText(record, journey.before+"Assistant.\n", read["version"]))
			_, carried, found := strings.Cut(refusal, ":\n")
			if !found {
				t.Fatalf("change_text with the version read before the edit error = %q, want it to carry the text now", refusal)
			}
			current := decode(t, carried)
			if current["text"] != journey.before+"Person.\n" || current["version"] == read["version"] {
				t.Errorf("change_text refused carrying %v, want the person's text with its own version", current)
			}
			checkBody(t, recordPath("feature-a/it01/"+journey.file), journey.before+"Person.\n")
			merged := journey.before + "Person.\nAssistant.\n"
			callTool(t, session, "change_text", withText(record, merged, current["version"]))

			checkBody(t, recordPath("feature-a/it01/"+journey.file), merged)
		})
	}
}

func withText(record map[string]any, text string, version any) map[string]any {
	return map[string]any{"type": record["type"], "number": record["number"], "text": text, "version": version}
}

func TestAPersonWhoseTextAnAssistantChangedWhileTheEditorWasOpenIsRefusedAndKeepsWhatWasTyped(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/it01/S001.md")
	session := startServer(t, checkout)
	// The editor is open until the test lets the person save.
	opened, saving := make(chan struct{}), make(chan struct{})
	open := sync.OnceFunc(func() { close(opened) })
	save := sync.OnceFunc(func() { close(saving) })
	standInEditor(t, func(*standin.Call) int {
		open()
		<-saving
		return 0
	}, adds(t, "", "Person.\n"))
	// The stand-in waits for its edits when it goes, and this one would wait for a test that failed before it saved.
	t.Cleanup(save)
	var stdout, stderr strings.Builder
	cmd := exec.Command(binary, "edit", "text", "1")
	cmd.Dir, cmd.Stdout, cmd.Stderr = checkout, &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	<-opened
	read := decode(t, callTool(t, session, "read_text", map[string]any{"number": 1}))
	callTool(t, session, "change_text", map[string]any{"number": 1, "text": storyText + "Assistant.\n", "version": read["version"]})
	save()

	err := cmd.Wait()

	reason, path, found := strings.Cut(strings.TrimSuffix(stderr.String(), "\n"), "\nNothing was written; your text is kept in ")
	want := fmt.Sprintf("xp edit: the text of story 1 changed since version %s was read, and nothing was written.\n"+
		"The text is now in %s.", read["version"], story)
	if !found || reason != want || err == nil || stdout.String() != "" {
		t.Fatalf("xp edit text refused: printed %q, error output %q, %v; want nothing, %q with where the text is kept, and a failure",
			stdout.String(), stderr.String(), err, want)
	}
	if kept, err := os.ReadFile(path); err != nil || string(kept) != storyText+"Person.\n" {
		t.Errorf("%s holds %q (%v), want what the person typed", path, kept, err)
	}
	checkBody(t, story, storyText+"Assistant.\n")
}
