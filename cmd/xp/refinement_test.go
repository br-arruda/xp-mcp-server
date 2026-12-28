package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnItemIsMarkedForRefinementAndRefinedAtTheCommandLine(t *testing.T) {
	checkout := projectWithABacklog(t)

	checkPrints(t, checkout, "Story 2 created in iteration 1.\n", "create", "story", "--iteration", "1", "--needs-refinement", "Two")
	_, refused, status := runXP(t, checkout, "status", "2", "in_progress")
	if want := "xp status: story 2 still needs refinement, so refine it first, and then take the mark away with xp edit --needs-refinement=false 2, or change_item with \"needs_refinement\" false\n"; refused != want || status != 1 {
		t.Errorf("the start says %q with exit status %d, want %q", refused, status, want)
	}
	if _, refused, status := runXP(t, checkout, "edit", "--needs-refinement=perhaps", "2"); status != 2 || !strings.Contains(refused, "give true or false") {
		t.Errorf("the flag says %q with exit status %d, want what it takes", refused, status)
	}
	if refined := mustRun(t, checkout, "edit", "--needs-refinement=false", "--acceptance-criteria", "It works.", "2"); !strings.HasPrefix(refined, "# Story 2: Two\n") {
		t.Errorf("xp edit printed\n%s\nwant no mark", refined)
	}
	if marked := mustRun(t, checkout, "edit", "--needs-refinement", "2"); !strings.HasPrefix(marked, "# Story 2: [Refine] Two\n") {
		t.Errorf("xp edit printed\n%s\nwant the mark", marked)
	}
	for itemType, letter := range map[string]string{"spike": "K", "bug": "B"} {
		mustRun(t, checkout, "create", itemType, "--iteration", "1", "--needs-refinement", "One more")
		if shown := unpadded(mustRun(t, checkout, "backlog", "--type", itemType)); !strings.Contains(shown, "| "+letter+" | normal | ready | - |") || !strings.Contains(shown, "| [Refine] One more |") {
			t.Errorf("xp backlog --type %s printed\n%s", itemType, shown)
		}
	}
}

func TestTheMarkOfTheRefinementIsBeforeTheTitleInWhatAPersonReadsAndApartForAProgram(t *testing.T) {
	checkout := projectWithABacklog(t)
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--needs-refinement", "--acceptance-criteria", "a", "--priority", "high", "Two")
	mustRun(t, checkout, "create", "story", "--needs-refinement", "[Refine] Three")

	for _, args := range [][]string{
		{"backlog"}, {"backlog", "--sort", "number"}, {"list", "items"}, {"search", "two"}, {"show", "iteration", "1"}, {"show", "2"}, {"show", "--only", "acceptance_criteria", "2"},
		{"list", "items", "--only", "acceptance_criteria"}, {"list", "criteria"},
	} {
		if printed := mustRun(t, checkout, args...); !strings.Contains(printed, "[Refine] Two") || strings.Contains(printed, "[Refine] [Refine]") {
			t.Errorf("xp %v printed\n%s\nwant the mark once before the title", args, printed)
		}
	}
	for _, args := range [][]string{
		{"backlog", "--output", "json"}, {"list", "items", "--output", "json"}, {"search", "--output", "json", "two"}, {"show", "iteration", "--output", "json", "1"},
		{"show", "--output", "json", "2"}, {"show", "--output", "json", "--only", "acceptance_criteria", "2"}, {"list", "criteria", "--output", "json"},
	} {
		if printed := mustRun(t, checkout, args...); !strings.Contains(printed, `"title": "Two"`) || !strings.Contains(printed, `"needs_refinement": true`) {
			t.Errorf("xp %v printed\n%s\nwant the mark apart from the title", args, printed)
		}
	}
	for _, args := range [][]string{{"backlog", "--output", "csv"}, {"list", "items", "--output", "csv"}} {
		_, rows := readSheet(t, "csv", mustRun(t, checkout, args...))
		for _, row := range rows {
			if want := map[string]string{"1": "", "2": "true", "3": "true"}[row["number"]]; row["needs_refinement"] != want || row["number"] == "2" && row["title"] != "Two" {
				t.Errorf("xp %v has the row %v, want the mark in a column of its own", args, row)
			}
		}
	}
}

func TestTheBacklogSaysThatWhatComesNextIsARefinement(t *testing.T) {
	checkout := projectWithABacklog(t)
	const says = "\nNext comes the refinement of 2, and not its code.\n"
	if shown := mustRun(t, checkout, "backlog"); strings.Contains(shown, "refinement") {
		t.Errorf("xp backlog printed\n%s\nwant nothing of a refinement", shown)
	}
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--needs-refinement", "--priority", "high", "Two")

	if shown := mustRun(t, checkout, "backlog"); !strings.HasPrefix(shown, "# Project feature-a\n"+says+"\n## Iteration 1") {
		t.Errorf("xp backlog printed\n%s\nwant %q", shown, says)
	}
	var backlog core.Backlog
	if err := json.Unmarshal([]byte(mustRun(t, checkout, "backlog", "--output", "json")), &backlog); err != nil || backlog.Next != 2 || !backlog.NextIsRefinement {
		t.Errorf("xp backlog --output json has next %d and next_is_refinement %v (%v)", backlog.Next, backlog.NextIsRefinement, err)
	}
}
