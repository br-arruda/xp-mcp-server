package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestThePriorityAndWhatAnItemDependsOnAreGivenAndChangedByFlagsAndInTheEditor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "spike", "--iteration", "1", "--uncertainties", "a", "--time-box", "1h", "--depends-on", "1", "Spike")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--priority", "high", "--depends-on", "1, K002", "Story")

	created := mustRun(t, checkout, "show", "3")
	edited := mustRun(t, checkout, "edit", "--priority", "low", "--depends-on", "2", "3")
	seen := filepath.Join(t.TempDir(), "seen.md")
	standInEditor(t, copiesTo(t, "", seen), replaces(t, "", "priority: low", "priority: normal", "[2]", "[1, 2]"))
	inEditor := mustRun(t, checkout, "edit", "3")
	cleared := mustRun(t, checkout, "edit", "--priority", "", "--depends-on", "", "3")

	for shown, want := range map[string]string{
		created: "- **Priority:** high\n- **Depends on:** 1, 2\n", edited: "- **Priority:** low\n- **Depends on:** 2\n", inEditor: "- **Priority:** normal\n- **Depends on:** 1, 2\n",
	} {
		if !strings.Contains(shown, "- **Status:** pending\n"+want) {
			t.Errorf("xp printed %q, want %q", shown, want)
		}
	}
	if strings.Contains(cleared, "\nPriority") || strings.Contains(cleared, "\nDepends") {
		t.Errorf("xp edit printed %q, want neither field", cleared)
	}
	if opened, err := os.ReadFile(seen); err != nil || !strings.Contains(string(opened), "\npriority: low\ndepends_on: [2]\n") {
		t.Errorf("the editor opened %s (%v), want both fields", opened, err)
	}
	if _, stderr, status := runXP(t, checkout, "edit", "--depends-on", "first", "3"); status != 1 || !strings.Contains(stderr, `"first" is not the number of a story, spike or bug`) {
		t.Errorf("xp edit --depends-on first: error output %q, exit status %d", stderr, status)
	}
}

func TestStartingAnItemWithAnOpenDependencyWarnsInEveryOutput(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--depends-on", "1", "Two")

	started := mustRun(t, checkout, "status", "2", "in_progress")
	mustRun(t, checkout, "status", "2", "pending")
	asJSON := mustRun(t, checkout, "status", "--output", "json", "2", "in_progress")

	warning := "story 2 was started before what it depends on is done: 1"
	if want := "Story 2 of iteration 1 is now in_progress.\nWarning: " + warning + "\n"; started != want {
		t.Errorf("xp status printed %q, want %q", started, want)
	}
	if !strings.Contains(asJSON, `"warning": "`+warning+`"`) {
		t.Errorf("xp status --output json printed %s, want the warning", asJSON)
	}
}
