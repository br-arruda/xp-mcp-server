package server_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestTheAnswerOfTheWriteThatCreatesTheRepositoryTellsOnceAboutSetup(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	session := connect(t, gittest.NewCheckout(t, origin))
	var first, second struct {
		Notices []string `json:"setup_notices"`
	}

	callTool(t, session, "create_project", map[string]any{"label": "feature-a", "programs": map[string]any{"git": git}}, &first)
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &second)

	if len(first.Notices) != 1 || !strings.Contains(first.Notices[0], "run xp setup") || len(second.Notices) > 0 {
		t.Errorf("the notices are %q and then %q, want one about xp setup, and no more", first.Notices, second.Notices)
	}
}

func TestAToolThatWritesASecretIsRefusedWithTheFileTheLineAndTheRule(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	gittest.AcceptHooks(t)

	refusal := callToolError(t, session, "create_iteration", map[string]any{"title": gittest.Secret})

	for _, part := range []string{filepath.FromSlash("feature-a/it01/iteration.md") + ":2: ", "rule false-rule", "take it out", "only when the person says"} {
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal is %q, want %q in it", refusal, part)
		}
	}
	if strings.Contains(refusal, gittest.Secret) {
		t.Errorf("the secret is in %q", refusal)
	}
}

func TestAToolIsRefusedWithHooksThatThePersonDidNotAcceptAndTheAssistantIsToldToAskThem(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	preCommit := gittest.AcceptHooks(t)
	gittest.WriteFile(t, filepath.Join(home, ".local/share/xp/.pre-commit-config.yaml"), "repos: [other]\n")

	refusal := callToolError(t, session, "create_iteration", map[string]any{"title": "First"})
	callTool(t, session, "read_backlog", map[string]any{}, &struct{}{})

	for _, part := range []string{"are not the ones that the person accepted", ".pre-commit-config.yaml", "run xp setup --only hooks,", "the person decides, and nobody accepts for them"} {
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal is %q, want %q in it", refusal, part)
		}
	}
	if calls := gittest.HookCalls(t, preCommit); len(calls) > 0 {
		t.Errorf("the hooks were called with %q", calls)
	}
	if told := session.InitializeResult().Instructions; !strings.Contains(told, "When a refusal says that the files at the root of the records are not the ones that the person accepted, run xp setup --only hooks,") ||
		!strings.Contains(told, "run xp setup --only hooks --accept-hooks only with their yes to that, and xp setup --only hooks --decline-hooks only with their no.") {
		t.Errorf("the instructions are %q, want what to do with hooks that changed", told)
	}
}

func TestOnWindowsTheAssistantIsToldOfSetupAndToAskNothingAboutTheHooks(t *testing.T) {
	for onWindows, want := range map[bool]string{
		false: `"setup_notices" says that the repository of the records was created: tell the person about xp setup, ask whether they want its hooks, and never accept for them. `,
		true:  `"setup_notices" says that the repository of the records was created: tell the person about xp setup, which offers no hooks on Windows yet, and ask nothing about them. `,
	} {
		t.Cleanup(system.Pretend(onWindows))
		gittest.IsolateOnANewHost(t)
		git, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		session := connect(t, gittest.NewCheckout(t, origin))

		var created struct {
			Notices []string `json:"setup_notices"`
		}
		callTool(t, session, "create_project", map[string]any{"label": "feature-a", "programs": map[string]any{"git": git}}, &created)

		if told := session.InitializeResult().Instructions; !strings.Contains(told, want) {
			t.Errorf("on Windows %t, the instructions are %q, want %q in them", onWindows, told, want)
		}
		if notices := strings.Join(created.Notices, "\n"); !strings.Contains(notices, "run xp setup") || onWindows != strings.Contains(notices, "not offered on Windows yet") ||
			onWindows == strings.Contains(notices, "asks the person before it installs anything") {
			t.Errorf("on Windows %t, the first write tells %q, want xp setup and, on Windows only, that the hooks are not offered", onWindows, notices)
		}
	}
}
