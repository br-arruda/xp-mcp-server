package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func use(t *testing.T, checkout, label string) {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.UseProject(label); err != nil {
		t.Fatal(err)
	}
}

func checkoutWithProjects(t *testing.T, labels ...string) string {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	session := connect(t, checkout)
	for _, label := range labels {
		callTool(t, session, "create_project", map[string]any{"label": label}, &struct{}{})
	}
	clearDefaults(t)
	return checkout
}

func clearDefaults(t *testing.T) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(gittest.Home(), ".local/state/xp/defaults")); err != nil {
		t.Fatal(err)
	}
}

func TestAProjectThatTheServerCreatesIsTheDefaultOfItsFolderForItsNextCallsToo(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	session := connect(t, checkout)
	if refusal := callToolError(t, session, "read_backlog", nil); !strings.Contains(refusal, `"feature-a", "feature-b"`) || !strings.Contains(refusal, "xp use <project>") {
		t.Errorf("read_backlog = %q, want the projects and what sets the default", refusal)
	}

	callTool(t, session, "create_project", map[string]any{"label": "feature-c"}, &struct{}{})

	for name, one := range map[string]*mcp.ClientSession{"the same session": session, "another": connect(t, checkout)} {
		if got := projectWritten(t, one, nil); got != "feature-c" {
			t.Errorf("%s wrote in %q, want the project that was created", name, got)
		}
	}
}

func projectWritten(t *testing.T, session *mcp.ClientSession, given map[string]any) string {
	t.Helper()
	arguments := map[string]any{"title": "Any"}
	for name, value := range given {
		arguments[name] = value
	}
	var written struct{ Project string }
	callTool(t, session, "create_iteration", arguments, &written)
	return written.Project
}

func TestACallIsOfTheProjectItNamesThenOfTheVariableThenOfTheDefaultOfTheFolder(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b", "feature-c")
	use(t, checkout, "feature-a")
	session := connect(t, checkout)

	if got := projectWritten(t, session, nil); got != "feature-a" {
		t.Errorf("create_iteration wrote in %q, want the default of the folder", got)
	}
	t.Setenv("XP_PROJECT", "feature-b")
	if got := projectWritten(t, session, nil); got != "feature-b" {
		t.Errorf("create_iteration wrote in %q, want the one of the variable", got)
	}
	if got := projectWritten(t, session, map[string]any{"project": "feature-c"}); got != "feature-c" {
		t.Errorf("create_iteration wrote in %q, want the one of the call", got)
	}
}

func TestADefaultChangedWhileTheServerRunsTakesNoSessionToAnotherProjectButAnswersTheNextCallAfterARefusal(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	session := connect(t, checkout)

	if refusal := callToolError(t, session, "read_backlog", map[string]any{}); !strings.Contains(refusal, `"feature-a", "feature-b"`) {
		t.Errorf("read_backlog with nothing chosen = %q, want the projects listed", refusal)
	}
	use(t, checkout, "feature-a")
	if got := projectWritten(t, session, nil); got != "feature-a" {
		t.Errorf("create_iteration after the refusal wrote in %q, want the default set meanwhile", got)
	}
	use(t, checkout, "feature-b")
	if got := projectWritten(t, session, nil); got != "feature-a" {
		t.Errorf("create_iteration wrote in %q, want the default that the session had", got)
	}
	if got := projectWritten(t, connect(t, checkout), nil); got != "feature-b" {
		t.Errorf("create_iteration of another server wrote in %q, want the default as it is now", got)
	}
}

func TestADefaultSetAfterARefusalForThereBeingNoProjectIsOfTheNextCall(t *testing.T) {
	checkout := checkoutWithProjects(t)
	session, other := connect(t, checkout), connect(t, checkout)
	if refusal := callToolError(t, session, "read_backlog", map[string]any{}); !strings.Contains(refusal, "there is no project") {
		t.Fatalf("read_backlog with no project = %q", refusal)
	}

	for _, label := range []string{"feature-a", "feature-b"} {
		callTool(t, other, "create_project", map[string]any{"label": label}, &struct{}{})
	}
	use(t, checkout, "feature-b")

	if got := projectWritten(t, session, nil); got != "feature-b" {
		t.Errorf("create_iteration after the refusal wrote in %q, want the default set meanwhile", got)
	}
}

func TestACallRefusedForAnotherReasonAlreadyKeepsTheSessionInItsProject(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	use(t, checkout, "feature-a")
	session := connect(t, checkout)
	callToolError(t, session, "read_item", map[string]any{"number": 999})

	use(t, checkout, "feature-b")

	if got := projectWritten(t, session, nil); got != "feature-a" {
		t.Errorf("create_iteration wrote in %q, want the project of the call that was refused", got)
	}
}

func TestASessionKeepsTheProjectThatItsCallsWereOfWhenAnotherAppearsAndIsRefusedWhenItIsGone(t *testing.T) {
	checkout := checkoutWithProjects(t, "first")
	session, other := connect(t, checkout), connect(t, checkout)
	if got := projectWritten(t, session, nil); got != "first" {
		t.Fatalf("create_iteration wrote in %q, want the only project", got)
	}

	callTool(t, other, "create_project", map[string]any{"label": "second"}, &struct{}{})
	use(t, checkout, "second")
	for range 3 {
		if got := projectWritten(t, session, nil); got != "first" {
			t.Errorf("create_iteration wrote in %q, want the project of the session", got)
		}
	}
	if got := projectWritten(t, session, map[string]any{"project": "second"}); got != "second" {
		t.Errorf("create_iteration wrote in %q, want the one of the call", got)
	}
	if got := projectWritten(t, session, nil); got != "first" {
		t.Errorf("create_iteration after a call that named another wrote in %q, want the project of the session", got)
	}

	if err := os.RemoveAll(filepath.Join(gittest.Home(), ".local", "share", "xp", "acme", "projects", "first")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		refusal := callToolError(t, session, "create_iteration", map[string]any{"title": "Lost"})
		if !strings.Contains(refusal, `"first"`) || !strings.Contains(refusal, `the argument "project"`) || !strings.Contains(refusal, `"second"`) {
			t.Errorf("create_iteration with the project gone = %q, want it, the argument and the other project", refusal)
		}
	}
}

func TestTheRefusalOfTheVariableNamesTheArgumentOfTheTool(t *testing.T) {
	checkout := checkoutWithProjects(t, "first")
	t.Setenv("XP_PROJECT", "gone")

	refusal := callToolError(t, connect(t, checkout), "read_backlog", map[string]any{})

	if !strings.Contains(refusal, "XP_PROJECT") || !strings.Contains(refusal, `the argument "project"`) || strings.Contains(refusal, "--project") {
		t.Errorf("read_backlog = %q, want the variable and the argument, and no flag", refusal)
	}
}

func TestEachAnswerOfAWriteNamesTheProjectWhereItWrote(t *testing.T) {
	checkout := checkoutWithProjects(t, "feature-a", "feature-b")
	use(t, checkout, "feature-b")
	session := connect(t, checkout)
	version := func() string { return readItem(t, session, 1).Version }

	for _, call := range []struct {
		tool      string
		arguments func() map[string]any
	}{
		{"create_iteration", func() map[string]any { return map[string]any{"title": "First"} }},
		{"create_story", func() map[string]any {
			return map[string]any{"iteration": 1, "title": "One", "acceptance_criteria": "- [x] It works."}
		}},
		{"create_spike", func() map[string]any { return map[string]any{"title": "Two"} }},
		{"create_bug", func() map[string]any { return map[string]any{"title": "Three"} }},
		{"change_item", func() map[string]any { return map[string]any{"number": 1, "version": version(), "title": "Other"} }},
		{"change_item_iteration", func() map[string]any { return map[string]any{"numbers": []int{1}, "iteration": "backlog"} }},
		{"change_item_iteration", func() map[string]any { return map[string]any{"numbers": []int{1}, "iteration": 1} }},
		{"change_item_status", func() map[string]any {
			return map[string]any{"number": 1, "version": version(), "status": "done", "decisions": "none", "result": "It works."}
		}},
		{"change_text", func() map[string]any { return map[string]any{"number": 1, "text": "## Notes\n\nMore.", "append": true} }},
		{"change_iteration", func() map[string]any { return map[string]any{"number": 1, "title": "Renamed"} }},
		{"close_iteration", func() map[string]any { return map[string]any{"number": 1} }},
		{"change_settings", func() map[string]any {
			var settings core.Settings
			callTool(t, session, "read_settings", map[string]any{}, &settings)
			return map[string]any{"version": settings.Version, "worktrees": "none"}
		}},
	} {
		var written struct{ Project string }
		callTool(t, session, call.tool, call.arguments(), &written)
		if written.Project != "feature-b" {
			t.Errorf("%s answered the project %q, want feature-b", call.tool, written.Project)
		}
	}
}
