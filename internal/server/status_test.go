package server_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestChangeStoryStatusReturnsTheStoryAsItIsAfterTheChangeAndReadStoryShowsTheSame(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)

	var started, discarded, read story
	callTool(t, session, "change_story_status",
		map[string]any{"iteration": "1", "label": "1", "status": "in_progress"}, &started)
	callTool(t, session, "change_story_status", map[string]any{
		"project": "feature-a", "iteration": "1", "label": "1", "status": "discarded", "reason": "Replaced by story 2",
	}, &discarded)
	callTool(t, session, "read_story", map[string]any{"iteration": "1", "label": "1"}, &read)

	if started.Status != "in_progress" || started.StartedAt == "" || started.UpdatedAt != started.StartedAt || started.ClosedAt != "" {
		t.Errorf("change_story_status to in_progress returned %+v, want it started now and not closed", started)
	}
	want := started
	want.Status, want.UpdatedAt, want.ClosedAt = "discarded", discarded.ClosedAt, discarded.ClosedAt
	want.Document = map[string]any{"acceptance_criteria": []any{"It works."}, "discard_reason": "Replaced by story 2"}
	if discarded.ClosedAt == "" || !reflect.DeepEqual(discarded, want) {
		t.Errorf("change_story_status to discarded returned %+v, want %+v with a closing date", discarded, want)
	}
	if !reflect.DeepEqual(read, discarded) {
		t.Errorf("read_story returned %+v, want %+v", read, discarded)
	}
}

func TestAStoryDoneOrDiscardedLeavesTheBacklogAndEntersTheCountOfItsIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"label": "1", "title": "First"}, &struct{}{})
	for _, label := range []string{"1", "2", "3"} {
		callTool(t, session, "create_story", map[string]any{
			"iteration": "1", "label": label, "title": "Story " + label,
			"document": map[string]any{"acceptance_criteria": []any{"It works."}},
		}, &struct{}{})
	}
	callTool(t, session, "change_story_status", map[string]any{"iteration": "1", "label": "1", "status": "done"}, &struct{}{})
	callTool(t, session, "change_story_status",
		map[string]any{"iteration": "1", "label": "2", "status": "discarded", "reason": "Obsolete"}, &struct{}{})
	callTool(t, session, "change_story_status", map[string]any{"iteration": "1", "label": "3", "status": "in_progress"}, &struct{}{})

	var backlog map[string]any
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	want := map[string]any{"iterations": []any{map[string]any{
		"label": "1", "title": "First", "done_stories": float64(1), "discarded_stories": float64(1),
		"stories": []any{map[string]any{"label": "3", "title": "Story 3", "status": "in_progress"}},
	}}}
	if !reflect.DeepEqual(backlog, want) {
		t.Errorf("read_backlog returned %v, want %v", backlog, want)
	}
}

func TestAChangeToTheStatusTheStoryHasOrOfAClosedStoryIsRefusedSayingSinceWhen(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	var started, done story
	callTool(t, session, "change_story_status", map[string]any{"iteration": "1", "label": "1", "status": "in_progress"}, &started)

	again := callToolError(t, session, "change_story_status", map[string]any{"iteration": "1", "label": "1", "status": "in_progress"})
	callTool(t, session, "change_story_status", map[string]any{"iteration": "1", "label": "1", "status": "done"}, &done)
	reopened := callToolError(t, session, "change_story_status", map[string]any{"iteration": "1", "label": "1", "status": "pending"})

	if want := `story "1" is already in_progress since ` + started.StartedAt; !strings.Contains(again, want) {
		t.Errorf("change_story_status to the same status error = %q, want one containing %q", again, want)
	}
	if want := `story "1" is done since ` + done.ClosedAt; !strings.Contains(reopened, want) || !strings.Contains(reopened, "never changes again") {
		t.Errorf("change_story_status of a done story error = %q, want one containing %q", reopened, want)
	}
}

func TestWhoStartsAStoryIsShownByReadStoryReadBacklogAndTheRefusalToStartItAgain(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)

	var started, read story
	var backlog map[string]any
	callTool(t, session, "change_story_status",
		map[string]any{"iteration": "1", "label": "1", "status": "in_progress", "by": "agent 7"}, &started)
	callTool(t, session, "read_story", map[string]any{"iteration": "1", "label": "1"}, &read)
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	again := callToolError(t, session, "change_story_status",
		map[string]any{"iteration": "1", "label": "1", "status": "in_progress", "by": "agent 8"})

	if started.StartedBy != "agent 7" || !reflect.DeepEqual(read, started) {
		t.Errorf("change_story_status returned %+v and read_story %+v, want both started by \"agent 7\"", started, read)
	}
	stories := backlog["iterations"].([]any)[0].(map[string]any)["stories"].([]any)
	if stories[0].(map[string]any)["started_by"] != "agent 7" {
		t.Errorf("read_backlog returned %v, want the story started by \"agent 7\"", backlog)
	}
	if want := `story "1" is already in_progress since ` + started.StartedAt + ` by "agent 7"`; !strings.Contains(again, want) {
		t.Errorf("change_story_status to in_progress again error = %q, want one containing %q", again, want)
	}
}
