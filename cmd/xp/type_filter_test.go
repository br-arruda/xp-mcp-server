package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestBacklogOfOneTypeLeavesOutTheIterationsWithNoneAndCountsTheWholeIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")

	none := mustRun(t, checkout, "backlog", "--type", "spike")
	addSpike(t, workspace, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--depends-on", "2", "Story two")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "a", "Story three")
	mustRun(t, checkout, "status", "--by", "ana", "1", "in_progress")
	started, err := workspace.ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	if want := "# Project feature-a\n\nThere is no open spike in this project.\n"; none != want {
		t.Errorf("xp backlog --type spike with no spike printed %q, want %q", none, want)
	}
	spikes := "# Project feature-a\n\n## Iteration 1: First\n\n0 of 3 done, 0 of 2 points done, 1 item without estimate\n\n" +
		"| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 2 | K | normal | ready | 30min | " + createdOn(t, checkout, "2") + " | Spike one | |\n"
	stories := "# Project feature-a\n\n## Iteration 1: First\n\n0 of 3 done, 0 of 2 points done, 1 item without estimate\n\n" +
		"| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 | S | normal | in progress | 2 | " + createdOn(t, checkout, "1") + " | Story one | |\n" +
		"| 3 | S | normal | waiting | - | " + createdOn(t, checkout, "3") + " | Story two | 2 |\n" +
		"\n**In progress:**\n\n- 1: " + core.StartInWords("laptop", "ana", started.Holder, started.StartedAt) + "\n" +
		"\n## Iteration 2: Second\n\n0 of 1 done, 0 of 0 points done, 1 item without estimate\n\n" +
		"| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 4 | S | normal | ready | - | " + createdOn(t, checkout, "4") + " | Story three | |\n"
	for given, want := range map[string]string{"spike": spikes, "K": spikes, "story": stories, "S": stories} {
		if got := unpadded(mustRun(t, checkout, "backlog", "--type", given)); got != want {
			t.Errorf("xp backlog --type %s printed\n%s\nwant\n%s", given, got, want)
		}
	}
}

func TestBacklogOfOneTypeHasOnlyItAlsoForAProgramAndStillSaysWhatToTakeInTheProject(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")

	asYAML := mustRun(t, checkout, "backlog", "--type", "spike", "--output", "yaml")

	if strings.Contains(asYAML, "Story one") || !strings.Contains(asYAML, "Spike one") || !strings.Contains(asYAML, "next: 1\n") {
		t.Errorf("xp backlog --type spike --output yaml printed %s, want only the spike, and story 1 as the next of the project", asYAML)
	}
	if help := mustRun(t, checkout, "backlog", "--help"); !strings.Contains(help, "in JSON and YAML, next is of the whole project") {
		t.Errorf("xp backlog --help printed %s, want what next is of", help)
	}
}
