package server_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

func TestChangeTextReplacesTheTextGivenTheVersionReadOrAppendsToItAndAnswersWhatReadTextAnswers(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	var read, replaced, appended, again map[string]any
	callTool(t, session, "read_text", map[string]any{"label": "1"}, &read)

	callTool(t, session, "change_text", map[string]any{"label": "1", "text": "# Context\n", "version": read["version"]}, &replaced)
	callTool(t, session, "change_text", map[string]any{"label": "1", "type": "story", "text": "More.\n", "append": true}, &appended)
	callTool(t, session, "read_text", map[string]any{"label": "1"}, &again)

	path := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations", "1", "1.md")
	if want := map[string]any{
		"project": "feature-a", "type": "story", "label": "1", "path": path, "text": "# Context\n", "version": "f1065d27e2505b53",
	}; !reflect.DeepEqual(replaced, want) {
		t.Errorf("change_text returned %v, want %v", replaced, want)
	}
	if !reflect.DeepEqual(appended, again) || again["text"] != "# Context\nMore.\n" {
		t.Errorf("change_text appending returned %v and read_text then %v, want both the whole text", appended, again)
	}
	var item map[string]any
	callTool(t, session, "read_item", map[string]any{"label": "1"}, &item)
	if want := map[string]any{"storage": "local", "path": "iterations/1/1.md"}; !reflect.DeepEqual(item["text_place"], want) {
		t.Errorf("read_item answered the text %v, want %v", item["text_place"], want)
	}
}

func TestChangeTextWithAStaleVersionIsRefusedAnsweringTheCurrentTextWithItsVersion(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	callTool(t, session, "change_text", map[string]any{"label": "1", "text": "Theirs.\n", "append": true}, &struct{}{})

	message := callToolError(t, session, "change_text", map[string]any{"label": "1", "text": "Mine.\n", "version": "e3b0c44298fc1c14"})

	if !strings.HasPrefix(message, `the text of story "1" changed since version e3b0c44298fc1c14 was read, and nothing was written;`) ||
		!strings.Contains(message, `"text":"Theirs.\n","version":"`) {
		t.Errorf("change_text with a stale version error = %q, want the refusal with the current text", message)
	}
}

func TestReadTextRefusesATextThatIsNotUTF8SayingThatAPersonReadsItAtTheCommandLine(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	texts := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations")
	if err := os.MkdirAll(filepath.Join(texts, "1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(texts, "1.md"), []byte("Latin-1 \xe9\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	message := callToolError(t, session, "read_text", map[string]any{"label": "1", "type": "iteration"})

	want := `the text of iteration "1" is in a file that is not UTF-8 text, so it cannot be answered here without damage; ` +
		`a person reads it at the command line, with "xp show text iteration 1"`
	if message != want {
		t.Errorf("read_text of a text that is not UTF-8 error = %q, want %q", message, want)
	}
}

func TestChangeTextNeitherReplacesNorAppendsToATextThatIsNotUTF8AndNeverAnswersIt(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	path := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations", "1", "1.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("caf\xe9 latin1"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("caf\xe9 latin1"))

	for _, arguments := range []map[string]any{
		{"label": "1", "text": "Mine.\n", "version": "e3b0c44298fc1c14"},
		{"label": "1", "text": "Mine.\n", "version": hex.EncodeToString(sum[:8])},
		{"label": "1", "text": "Mine.\n", "append": true},
	} {
		message := callToolError(t, session, "change_text", arguments)

		want := `the text of story "1" is in a file that is not UTF-8 text, so it cannot be answered here without damage; ` +
			`a person reads it at the command line, with "xp show text story 1"`
		if message != want {
			t.Errorf("change_text %v error = %q, want %q", arguments, message, want)
		}
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "caf\xe9 latin1" {
		t.Errorf("%s holds %q (%v), want it untouched", path, content, err)
	}
}

func TestTheToolsThatAnswerOrMoveTheTextOfARecordSaySo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	said := map[string][]string{
		"read_iterations":      {"text_place"},
		"read_iteration":       {"text_place"},
		"read_item":            {"text_place"},
		"close_iteration":      {"text_place"},
		"change_item_position": {"its text goes along", "already holds a file"},
	}
	for _, tool := range listed.Tools {
		for _, want := range said[tool.Name] {
			if !strings.Contains(tool.Description, want) {
				t.Errorf("the description of %s is %q, want it to say %q", tool.Name, tool.Description, want)
			}
		}
	}
}
