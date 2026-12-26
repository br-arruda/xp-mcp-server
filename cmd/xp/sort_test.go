package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestXPBacklogHasTheComputedOrderAndSortGivesAnother(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--priority", "high", "--depends-on", "3", "Two")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--priority", "low", "Three")
	mustRun(t, checkout, "status", "3", "in_progress")

	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--priority", "high", "Four")

	for want, args := range map[string][]string{"3 4 1 2": nil, "2 4 1 3": {"--sort", "priority"}, "1 2 3 4": {"--sort", "number"}} {
		table := mustRun(t, checkout, append([]string{"backlog"}, args...)...)

		if got := numbersFoundIn(table, `(?m)^\| (\d) `); got != want {
			t.Errorf("xp backlog %v printed %q, want the order %s", args, table, want)
		}
	}
	asJSON := mustRun(t, checkout, "backlog", "--output", "json", "--sort", "number")
	if got := numbersFoundIn(asJSON, `(?m)^ {10}"number": (\d)`); got != "3 1 4 2" {
		t.Errorf("xp backlog --output json --sort number printed %s, want each state sorted", asJSON)
	}
}

func numbersFoundIn(printed, pattern string) string {
	var all []string
	for _, found := range regexp.MustCompile(pattern).FindAllStringSubmatch(printed, -1) {
		all = append(all, found[1])
	}
	return strings.Join(all, " ")
}

func projectWithTwoIterations(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "iteration", "Second")
	for _, story := range [][]string{{"2", "insane", "Two"}, {"1", "low", "Three"}, {"2", "high", "Four"}} {
		mustRun(t, checkout, "create", "story", "--iteration", story[0], "--acceptance-criteria", "a", "--priority", story[1], story[2])
	}
	mustRun(t, checkout, "status", "4", "in_progress")
	return checkout
}

func TestTheBacklogIsSortedAcrossTheIterationsByTheColumnsInTheOrderGiven(t *testing.T) {
	checkout := projectWithTwoIterations(t)

	for given, want := range map[string]string{"priority": "2 4 1 3", "iteration,priority": "1 3 2 4", "status,iteration,priority": "4 1 3 2"} {
		table := mustRun(t, checkout, "backlog", "--sort", given)
		asCSV := mustRun(t, checkout, "backlog", "--sort", given, "--output", "csv")

		if got := numbersFoundIn(table, `(?m)^\| (\d) `); got != want || strings.Contains(table, "## Iteration") {
			t.Errorf("xp backlog --sort %s printed %s, want one table in the order %s", given, table, want)
		}
		if got := numbersFoundIn(asCSV, `(?m)^(\d),`); got != want {
			t.Errorf("xp backlog --sort %s --output csv printed %s, want the order %s", given, asCSV, want)
		}
	}
}

func TestTheListsOfItemsAreSortedByTheSameColumnsAsTheBacklog(t *testing.T) {
	checkout := projectWithTwoIterations(t)
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--priority", "insane", "Five")
	mustRun(t, checkout, "status", "--reason", "Not wanted", "5", "discarded")

	for given, want := range map[string]string{
		"priority": "2 5 4 1 3", "iteration,priority": "5 1 3 2 4", "status,iteration,priority": "4 1 3 2 5", "created": "1 2 3 4 5", "title": "5 4 1 3 2",
	} {
		for format, pattern := range map[string]string{"text": `(?m)^\| (\d) `, "csv": `(?m)^(\d),`, "tsv": `(?m)^(\d)\t`, "json": `"number": (\d)`, "yaml": `number: (\d)`} {
			printed := mustRun(t, checkout, "list", "items", "--sort", given, "--output", format)

			if got := numbersFoundIn(printed, pattern); got != want {
				t.Errorf("xp list items --sort %s --output %s printed %s, want the order %s", given, format, printed, want)
			}
		}
	}
	if printed := mustRun(t, checkout, "list", "stories", "--sort", "priority", "--only", "acceptance_criteria"); numbersFoundIn(printed, `(?m)^# Story (\d)`) != "2 5 4 1 3" {
		t.Errorf("xp list stories --sort priority --only acceptance_criteria printed %s, want the order 2 5 4 1 3", printed)
	}
}
