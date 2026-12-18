package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheCodeOfASpikeIsGivenWhileItIsOpenOrWhenItIsConcludedAndShownInEveryFormat(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	mustRun(t, checkout, "edit", "settings", "--storage", "repository", "--path", "spikes/", "spikes")

	edited := mustRun(t, checkout, "edit", "--code", "spike/probe@1a2b3c4", "2")
	concluded := mustRun(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "--findings", "It works.", "--code", "spike/probe@5d6e7f8", "2", "done")

	if want := "\n- **Code:** spikes/K002 in the commit 1a2b3c4 of the branch spike/probe\n"; !strings.Contains(edited, want) {
		t.Errorf("xp edit --code printed %q, want %q", edited, want)
	}
	if want := "Spike 2 of iteration 1 is now done.\nIts code: spikes/K002 in the commit 5d6e7f8 of the branch spike/probe\n"; concluded != want {
		t.Errorf("xp status --code printed %q, want %q", concluded, want)
	}
	shown := mustRun(t, checkout, "show", "2")
	if want := "\n- **Code:** spikes/K002 in the commit 5d6e7f8 of the branch spike/probe\n\nTo open it:\n\n```\n"; !strings.Contains(shown, want) {
		t.Errorf("xp show printed %q, want %q", shown, want)
	}
	var answered core.Item
	if err := json.Unmarshal([]byte(mustRun(t, checkout, "show", "--output", "json", "2")), &answered); err != nil || answered.Code == nil ||
		answered.Code.Commit != "5d6e7f8" || !strings.Contains(shown, "\nTo open it:\n\n```\n"+answered.Code.Open+"\n```\n") {
		t.Errorf("xp show --output json answered %+v (%v), want the code that the text shows", answered, err)
	}
	if yaml := mustRun(t, checkout, "show", "--output", "yaml", "2"); !strings.Contains(yaml, "\n  branch: spike/probe\n") {
		t.Errorf("xp show --output yaml printed %q, want the branch", yaml)
	}
}
