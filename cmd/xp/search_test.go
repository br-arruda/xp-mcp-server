package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestSearchPrintsTheTableOfAListWithTheLineWhereAWordWasFound(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- The gravação ends.", "--tags", "cli", "Two")

	header := "# Project feature-a\n\n| NUMBER | TYPE | ITERATION | PRIORITY | STATUS | ESTIMATE | TITLE | LINE | NEEDS |"
	rule := "\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |"
	for _, search := range []struct {
		args []string
		want string
	}{
		{[]string{"WORKS", "story"}, header + rule + "\n| 1 | story | 1 | normal | ready | 2 | Story one | Story one | |\n"},
		{[]string{"gravacao"}, header + " TAGS |" + rule + " --- |\n| 3 | story | 1 | normal | ready | - | Two | - [ ] The gravação ends. | | cli |\n"},
		{[]string{"--type", "K", "does it"}, header + rule + "\n| 2 | spike | 1 | normal | ready | 30min | Spike one | Does it work? | |\n"},
		{[]string{"--tag", "cli", "story"}, "# Project feature-a\n\nThere is no open story, spike or bug with all these words to list in this project.\n"},
		{[]string{"--status", "all", "nowhere"}, "# Project feature-a\n\nThere is no story, spike or bug with all these words to list in this project.\n"},
	} {
		if got := unpadded(mustRun(t, checkout, append([]string{"search"}, search.args...)...)); got != search.want {
			t.Errorf("xp search %q printed\n%s\nwant\n%s", search.args, got, search.want)
		}
	}
}

func TestSearchAnswersAProgramInTheFormatsOfAList(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	columns := "number,type,iteration,priority,status,points,time_box,title,needs,tags,started_on,started_by,agent,worktree,branch,started_at,blocked,blocked_at,needs_refinement,line\n"
	row := "1,story,1,normal,pending,2,,Story one,,,,,,,,,,,,- [x] It works.\n"
	for format, want := range map[string]string{
		"csv": columns + row, "tsv": strings.ReplaceAll(columns+row, ",", "\t"),
		"json": `"line": "- [x] It works."`, "yaml": "line: '- [x] It works.'\n",
	} {
		if got := mustRun(t, checkout, "search", "--output", format, "works"); !strings.Contains(got, want) {
			t.Errorf("xp search --output %s printed\n%s\nwant\n%s", format, got, want)
		}
	}
	if got := mustRun(t, checkout, "list", "items", "--output", "csv"); strings.Contains(got, "line") {
		t.Errorf("xp list items --output csv printed\n%s\nwant no column of the line", got)
	}
}

func TestAFlagAfterTheWordsOfASearchIsRefusedAndNotSearchedFor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "search", "story", "--status", "all")
	if want := "xp search: \"--status\" comes after a word; give the flags first, and a word without the hyphens it starts with\n"; stdout != "" || stderr != want || status != 2 {
		t.Errorf("xp search story --status all: printed %q, error output %q, exit status %d; want nothing, %q and 2", stdout, stderr, status, want)
	}
	if _, stderr, status := runXP(t, checkout, "search"); !strings.HasPrefix(stderr, "xp search: needs <words>\nusage: ") || status != 2 {
		t.Errorf("xp search: error output %q, exit status %d; want the words asked for and 2", stderr, status)
	}
}
