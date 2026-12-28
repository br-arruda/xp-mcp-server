package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func checkPrints(t *testing.T, checkout, want string, args ...string) {
	t.Helper()
	if got := mustRun(t, checkout, args...); got != want {
		t.Errorf("xp %s printed\n%s\nwant\n%s", strings.Join(args, " "), got, want)
	}
}

func projectWithABacklog(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	return checkout
}

func TestAnItemGoesToTheBacklogWithItsTitleAndIsPlannedFromThere(t *testing.T) {
	checkout := projectWithABacklog(t)

	checkPrints(t, checkout, "Story 2 created in the backlog. To plan it: xp move --iteration <number> 2\n", "create", "story", "Two")
	if shown := mustRun(t, checkout, "show", "2"); !strings.Contains(shown, "- **Iteration:** none; it is in the backlog\n") {
		t.Errorf("xp show printed\n%s", shown)
	}
	_, refused, status := runXP(t, checkout, "status", "2", "in_progress")
	if want := "xp status: story 2 is in the backlog, and it starts only in an iteration; put it in one first, with xp move --iteration <number> 2, or change_item_iteration\n"; refused != want || status != 1 {
		t.Errorf("the start says %q with exit status %d, want %q", refused, status, want)
	}
	mustRun(t, checkout, "edit", "--acceptance-criteria", "It works.", "2")
	checkPrints(t, checkout, "Story 2 is now in iteration 1.\n", "move", "--iteration", "1", "2")
	checkPrints(t, checkout, "Story 2 is now in the backlog.\n", "move", "--iteration", "backlog", "2")
	if criteria := mustRun(t, checkout, "list", "criteria", "--iteration", "backlog"); !strings.Contains(criteria, "The backlog, pending, normal priority; 0 of 1 met") {
		t.Errorf("xp list criteria printed\n%s", criteria)
	}
	checkPrints(t, checkout, "Story 2 of the backlog is now deleted; it was pending.\n", "delete", "2")
	if deleted := mustRun(t, checkout, "list", "items", "--deleted"); !strings.Contains(deleted, "| 2      | story | -         |") {
		t.Errorf("xp list items --deleted printed\n%s", deleted)
	}
	if sheet := mustRun(t, checkout, "list", "items", "--deleted", "--output", "csv"); !strings.Contains(sheet, "\n2,story,,Two,pending,") {
		t.Errorf("xp list items --deleted --output csv printed\n%s", sheet)
	}
	checkPrints(t, checkout, "Story 2 of the backlog is back, pending.\n", "recover", "2", "pending")
	checkPrints(t, checkout, "Story 2 of the backlog is now discarded.\n", "status", "--reason", "a", "2", "discarded")
}

func TestTheRecordOfANewItemInTheBacklogSaysHowToPlanIt(t *testing.T) {
	checkout := projectWithABacklog(t)
	const says = "it is in the backlog; to plan it, xp move --iteration <number> %d, or change_item_iteration"
	for n, args := range [][]string{{"story", "--output", "json"}, {"spike", "--output", "yaml"}, {"bug", "--output", "json"}} {
		printed := mustRun(t, checkout, append(append([]string{"create"}, args...), "Two")...)
		// YAML reads JSON too.
		var created struct {
			ToPlan string `yaml:"to_plan"`
		}
		if err := yaml.Unmarshal([]byte(printed), &created); err != nil || created.ToPlan != fmt.Sprintf(says, n+2) {
			t.Errorf("xp create %v printed\n%s\n(%v), want how to plan it", args, printed, err)
		}
	}
	if shown := mustRun(t, checkout, "show", "--output", "json", "2"); strings.Contains(shown, "to_plan") {
		t.Errorf("xp show printed\n%s\nwant to_plan only in the answer to the creation", shown)
	}
}

func TestTheBacklogIsShownAfterTheIterationsAndCutWhenItIsLong(t *testing.T) {
	checkout := projectWithABacklog(t)
	mustRun(t, checkout, "create", "bug", "--tags", "cli", "Two")
	mustRun(t, checkout, "create", "story", "--priority", "high", "Three")

	shown := mustRun(t, checkout, "backlog")
	_, unplanned, isThere := strings.Cut(shown, "\n## Backlog\n\n2 items in no iteration\n\n")
	if got := numbersFoundIn(unplanned, `(?m)^\| (\d) `); !isThere || got != "3 2" || strings.Contains(unplanned, "ready") {
		t.Errorf("xp backlog printed\n%s\nwant the items in no iteration at the end, by priority", shown)
	}
	for _, narrowed := range [][]string{{"--type", "bug"}, {"--tag", "cli"}} {
		if shown := mustRun(t, checkout, append([]string{"backlog"}, narrowed...)...); !strings.Contains(shown, "\n1 item in no iteration\n") || strings.Contains(shown, "There is no open") {
			t.Errorf("xp backlog %v printed\n%s\nwant the bug", narrowed, shown)
		}
	}
	if sorted := mustRun(t, checkout, "backlog", "--sort", "iteration"); numbersFoundIn(sorted, `(?m)^\| (\d) `) != "1 2 3" || !strings.Contains(sorted, "| -         |") {
		t.Errorf("xp backlog --sort iteration printed\n%s", sorted)
	}
	if sheet := mustRun(t, checkout, "backlog", "--output", "csv"); !strings.Contains(sheet, "\n3,story,,high,pending,pending,") {
		t.Errorf("xp backlog --output csv printed\n%s", sheet)
	}
	_, sorted, _ := strings.Cut(mustRun(t, checkout, "backlog", "--output", "json", "--sort", "number"), `"unplanned": `)
	if found := numbersFoundIn(sorted, `"number": (\d)`); found != "2 3" {
		t.Errorf("xp backlog --output json --sort number has the items in no iteration as %s, want them sorted too", found)
	}
	for _, args := range [][]string{{"list", "items", "--output", "csv"}, {"search", "--output", "csv", "three"}} {
		if sheet := mustRun(t, checkout, args...); !strings.Contains(sheet, "\n3,story,,high,pending,") {
			t.Errorf("xp %v printed\n%s", args, sheet)
		}
	}
	if listed := mustRun(t, checkout, "list", "items", "--iteration", "backlog"); numbersFoundIn(listed, `(?m)^\| (\d) `) != "3 2" {
		t.Errorf("xp list items --iteration backlog printed\n%s", listed)
	}

	for n := range 19 {
		mustRun(t, checkout, "create", "story", fmt.Sprint("More ", n))
	}
	if shown := mustRun(t, checkout, "backlog"); !strings.Contains(shown, "\n21 items in no iteration; only the first 20 are here; to see all, `xp list items --iteration backlog`\n") || strings.Contains(shown, "More 18") {
		t.Errorf("xp backlog printed\n%s", shown)
	}
	var whole core.Backlog
	if err := json.Unmarshal([]byte(mustRun(t, checkout, "backlog", "--output", "json")), &whole); err != nil || len(whole.Unplanned) != 21 || whole.UnplannedCut != "" {
		t.Errorf("xp backlog --output json has %d items in no iteration (%v), want all", len(whole.Unplanned), err)
	}
}

func TestManyItemsMoveWithOneCommandOrNoneDoes(t *testing.T) {
	checkout := projectWithABacklog(t)
	for _, title := range []string{"Two", "Three"} {
		mustRun(t, checkout, "create", "story", "--acceptance-criteria", "- It works.", title)
	}
	mustRun(t, checkout, "create", "bug", "Four")

	refused := "xp move: nothing was moved:\n" +
		"bug 4 cannot go to iteration 1 without evidence; write what is missing first, with xp edit 4, or change_item\n" +
		"story, spike or bug 9 does not exist in project \"feature-a\"\n"
	if printed, stderr, status := runXP(t, checkout, "move", "--iteration", "1", "2", "4", "9", "3"); printed != "" || stderr != refused || status != 1 {
		t.Errorf("xp move printed %q, error output %q, exit status %d; want nothing, %q and 1", printed, stderr, status, refused)
	}
	for says, args := range map[string][]string{
		"xp move: nothing was moved:\n4 is a bug, not a story\n":                {"story", "--iteration", "1", "2", "4"},
		"xp move: \"--iteration\" comes after a number; give the flags first\n": {"2", "3", "--iteration", "1"},
		"xp move: moving a story needs --iteration\n":                           {"2", "3"},
	} {
		if _, stderr, status := runXP(t, checkout, append([]string{"move"}, args...)...); stderr != says || status == 0 {
			t.Errorf("xp move %v: error output %q, exit status %d; want %q", args, stderr, status, says)
		}
	}

	checkPrints(t, checkout, "Story 2 is now in iteration 1.\nStory 1 was already in iteration 1.\nStory 3 is now in iteration 1.\n", "move", "--iteration", "1", "2", "1", "3")

	var moved core.Moved
	if err := json.Unmarshal([]byte(mustRun(t, checkout, "move", "--output", "json", "--iteration", "backlog", "2", "4", "3")), &moved); err != nil ||
		moved.Number != 2 || len(moved.Others) != 2 || moved.Others[1].Number != 3 || len(moved.AlreadyThere) != 1 || moved.AlreadyThere[0] != 4 {
		t.Errorf("xp move --output json answered %+v (%v), want 2 with 4 and 3, and that 4 was there", moved, err)
	}
	var one map[string]any
	if err := json.Unmarshal([]byte(mustRun(t, checkout, "move", "--output", "json", "--iteration", "1", "2")), &one); err != nil || one["number"] != 2.0 || one["others"] != nil {
		t.Errorf("xp move --output json of one answered %v (%v), want the item alone", one, err)
	}
}
