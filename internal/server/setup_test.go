package server_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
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

	if len(first.Notices) != 1 || !strings.Contains(first.Notices[0], "xp setup, which asks the person") || len(second.Notices) > 0 {
		t.Errorf("the notices are %q and then %q, want one about xp setup, and no more", first.Notices, second.Notices)
	}
}

func TestAToolThatWritesASecretIsRefusedWithTheFileTheLineAndTheRule(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	gittest.AcceptHooks(t)

	refusal := callToolError(t, session, "create_iteration", map[string]any{"title": gittest.Secret})

	for _, part := range []string{"feature-a/it01/iteration.md:2: ", "rule false-rule", "take it out", "only when the person says"} {
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal is %q, want %q in it", refusal, part)
		}
	}
	if strings.Contains(refusal, gittest.Secret) {
		t.Errorf("the secret is in %q", refusal)
	}
}
