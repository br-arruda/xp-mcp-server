package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheBacklogAndTheListsShowTheTagsAndAreNarrowedToTheItemsWithAllOfThem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	without := unpadded(mustRun(t, checkout, "backlog"))
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "cli,docs", "Two")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "cli", "Three")

	header := "| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS | TAGS |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n"
	both := "| 2 | S | normal | ready | - | " + createdOn(t, checkout, "2") + " | Two | | cli, docs |\n"
	for _, args := range [][]string{{"--tag", "cli", "--tag", "DOCS"}, {"--tag", "cli, docs"}} {
		want := "# Project feature-a\n\n## Iteration 1: First\n\n0 of 3 done, 0 of 2 points done, 2 items without estimate\n\n" + header + both
		if got := unpadded(mustRun(t, checkout, append([]string{"backlog"}, args...)...)); got != want {
			t.Errorf("xp backlog %v printed\n%s\nwant\n%s", args, got, want)
		}
	}
	if strings.Contains(without, "TAGS") {
		t.Errorf("xp backlog with no tags printed\n%s\nwant no column of tags", without)
	}
	listed := unpadded(mustRun(t, checkout, "list", "items", "--tag", "cli"))
	for _, want := range []string{"| NEEDS | TAGS |\n", "| Two | | cli, docs |\n", "| Three | | cli |\n"} {
		if !strings.Contains(listed, want) || strings.Contains(listed, "Story one") {
			t.Errorf("xp list items --tag cli printed\n%s\nwant %q and not the story with no tags", listed, want)
		}
	}
	if asCSV := mustRun(t, checkout, "list", "items", "--tag", "docs", "--output", "csv"); !strings.Contains(asCSV, ",needs,tags,") || !strings.Contains(asCSV, ",Two,,cli docs,") {
		t.Errorf("xp list items --output csv printed\n%s\nwant the tags in one cell", asCSV)
	}
	if asYAML := mustRun(t, checkout, "backlog", "--tag", "docs", "--output", "yaml"); !strings.Contains(asYAML, "tags:\n") || !strings.Contains(asYAML, "- cli\n") || strings.Contains(asYAML, "Three") {
		t.Errorf("xp backlog --output yaml printed\n%s\nwant the tags as a list", asYAML)
	}
	if none := mustRun(t, checkout, "backlog", "--tag", "ux"); !strings.Contains(none, "There is no open item with the tags ux in this project.") {
		t.Errorf("xp backlog --tag ux printed %q, want that there is none", none)
	}
}

func TestAnEmptyTagOrOneWithASpaceIsRefusedByEveryFlag(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	for _, args := range [][]string{
		{"backlog", "--tag", ""}, {"backlog", "--tag", "a,,b"}, {"backlog", "--tag", "cli docs"}, {"list", "items", "--tag", ""},
		{"edit", "--tags", "two words", "1"}, {"edit", "--tags", "a,,b", "1"},
		{"create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "cli docs", "Two"},
	} {
		stdout, stderr, status := runXP(t, checkout, args...)
		if status == 0 || !strings.Contains(stderr, "is not a tag; give words of letters and digits") {
			t.Errorf("xp %q: printed %q, error output %q, exit status %d; want the tag refused with its rule", args, stdout, stderr, status)
		}
	}
	if story := mustRun(t, checkout, "edit", "--tags", " CLI , docs ", "1"); !strings.Contains(story, "- **Tags:** cli, docs\n") {
		t.Errorf("xp edit --tags printed %q, want both tags", story)
	}
}
