package server_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const storyText = "\n## Acceptance criteria\n\n- [x] It works.\n"

func TestReadTextAnswersTheTextOfAStoryOrOfAnIterationWithItsPathAndVersion(t *testing.T) {
	session := newSession(t)

	var story, iteration core.Text
	callTool(t, session, "read_text", map[string]any{"project": "feature-a", "number": 1}, &story)
	callTool(t, session, "read_text", map[string]any{"number": 1, "type": "iteration"}, &iteration)

	if want := (core.Text{Project: "feature-a", Type: "story", Number: 1, Path: readItem(t, session, 1).Path, Text: storyText, Version: story.Version}); story != want || story.Version == "" {
		t.Errorf("read_text of story 1 returned %+v, want %+v", story, want)
	}
	if iteration.Type != "iteration" || iteration.Text != "" || !strings.HasSuffix(iteration.Path, filepath.FromSlash("/it01/iteration.md")) || iteration.Version == "" {
		t.Errorf("read_text of iteration 1 returned %+v, want its empty text", iteration)
	}
	if message := callToolError(t, session, "read_text", map[string]any{"number": 1, "type": "spike"}); message != "1 is a story, not a spike" {
		t.Errorf("read_text of story 1 as a spike error = %q", message)
	}
}

func TestChangeTextReplacesTheTextGivenTheVersionReadOrAppendsToIt(t *testing.T) {
	session := newSession(t)
	var read, replaced, appended, again core.Text
	callTool(t, session, "read_text", map[string]any{"number": 1}, &read)

	callTool(t, session, "change_text", map[string]any{"number": 1, "text": "Why.\n" + storyText, "version": read.Version}, &replaced)
	callTool(t, session, "change_text", map[string]any{"number": 1, "type": "story", "text": "\n## Notes\n", "append": true}, &appended)
	callTool(t, session, "read_text", map[string]any{"number": 1}, &again)
	stale := callToolError(t, session, "change_text", map[string]any{"number": 1, "text": "Mine.\n", "version": read.Version})

	if replaced.Text != "Why.\n"+storyText || appended != again || again.Text != replaced.Text+"\n## Notes\n" {
		t.Errorf("change_text returned %+v and then %+v, want the whole text each time", replaced, appended)
	}
	if !strings.HasPrefix(stale, "the text of story 1 changed since version "+read.Version+" was read, and nothing was written;") ||
		!strings.Contains(stale, `"version":"`+again.Version+`"`) {
		t.Errorf("change_text with a stale version error = %q, want the refusal with the current text", stale)
	}
}
