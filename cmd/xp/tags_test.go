package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheTagsOfAnItemAreGivenAndChangedByFlagsAndInTheEditor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "spike", "--iteration", "1", "--uncertainties", "a", "--time-box", "1h", "--tags", "api", "Spike")
	mustRun(t, checkout, "create", "bug", "--iteration", "1", "--evidence", "a", "--tags", "UX", "Bug")
	created := mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "CLI, docs,cli", "--output", "json", "Story")

	shown := mustRun(t, checkout, "show", "4")
	edited := mustRun(t, checkout, "edit", "--tags", "docs,perf", "4")
	standInEditor(t, replaces(t, "", "[docs, perf]", "[docs, Perf, ux]"))
	inEditor := mustRun(t, checkout, "edit", "4")
	cleared := mustRun(t, checkout, "edit", "--tags", "", "4")

	if !strings.Contains(created, "\"tags\": [\n    \"cli\",\n    \"docs\"\n  ]") {
		t.Errorf("xp create printed %q, want the tags as a list", created)
	}
	for printed, want := range map[string]string{shown: "cli, docs", edited: "docs, perf", inEditor: "docs, perf, ux"} {
		if !strings.Contains(printed, "- **Tags:** "+want+"\n") {
			t.Errorf("xp printed %q, want the tags %s", printed, want)
		}
	}
	if strings.Contains(cleared, "**Tags:**") {
		t.Errorf("xp edit printed %q, want no tags", cleared)
	}
	if _, stderr, status := runXP(t, checkout, "edit", "--tags", "a;b", "4"); status != 1 || !strings.Contains(stderr, `"a;b" is not a tag`) {
		t.Errorf("xp edit --tags a;b: error output %q, exit status %d", stderr, status)
	}
}
