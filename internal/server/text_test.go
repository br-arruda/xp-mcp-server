package server_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestReadTextAnswersTheTextOfAStoryOrOfAnIterationWithItsPathAndVersion(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	texts := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations")
	if err := os.MkdirAll(filepath.Join(texts, "1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(texts, "1", "1.md"), []byte("# Context\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var story, iteration map[string]any
	callTool(t, session, "read_text", map[string]any{"project": "feature-a", "label": "1"}, &story)
	callTool(t, session, "read_text", map[string]any{"label": "1", "type": "iteration"}, &iteration)

	if want := map[string]any{
		"project": "feature-a", "type": "story", "label": "1", "path": filepath.Join(texts, "1", "1.md"),
		"text": "# Context\n", "version": "f1065d27e2505b53",
	}; !reflect.DeepEqual(story, want) {
		t.Errorf("read_text of story 1 returned %v, want %v", story, want)
	}
	if want := map[string]any{
		"project": "feature-a", "type": "iteration", "label": "1", "path": filepath.Join(texts, "1.md"),
		"text": "", "version": "e3b0c44298fc1c14",
	}; !reflect.DeepEqual(iteration, want) {
		t.Errorf("read_text of iteration 1 returned %v, want %v", iteration, want)
	}
}

func TestReadTextChecksTheGivenTypeAndAnswersOnlyThatTheLabelBelongsToADeletedItem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	session := connect(t, checkout)
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	callTool(t, session, "create_story", map[string]any{
		"iteration": "1", "label": "2", "title": "Deleted", "document": map[string]any{"acceptance_criteria": []any{"It works."}},
	}, &struct{}{})
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "2"}); err != nil {
		t.Fatal(err)
	}

	for _, call := range []struct {
		arguments map[string]any
		want      string
	}{
		{map[string]any{"label": "1", "type": "spike"}, `"1" is a story, not a spike`},
		{map[string]any{"label": "2"}, `"2" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`},
		{map[string]any{"label": "2", "type": "story"}, `"2" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`},
	} {
		if message := callToolError(t, session, "read_text", call.arguments); message != call.want {
			t.Errorf("read_text %v error = %q, want %q", call.arguments, message, call.want)
		}
	}
}
