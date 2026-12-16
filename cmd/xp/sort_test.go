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
	numbers := func(printed, pattern string) string {
		var all []string
		for _, found := range regexp.MustCompile(pattern).FindAllStringSubmatch(printed, -1) {
			all = append(all, found[1])
		}
		return strings.Join(all, " ")
	}

	for want, args := range map[string][]string{"3 1 2": nil, "2 1 3": {"--sort", "priority"}, "1 2 3": {"--sort", "number"}} {
		table := mustRun(t, checkout, append([]string{"backlog"}, args...)...)
		asJSON := mustRun(t, checkout, append([]string{"backlog", "--output", "json"}, args...)...)

		if got := numbers(table, `(?m)^  (\d) `); got != want {
			t.Errorf("xp backlog %v printed %q, want the order %s", args, table, want)
		}
		if got := numbers(asJSON, `(?m)^ {10}"number": (\d)`); got != want {
			t.Errorf("xp backlog %v --output json printed %s, want the order %s", args, asJSON, want)
		}
	}
	_, stderr, status := runXP(t, checkout, "backlog", "--sort", "age")
	if want := `unknown column "age"; use number, priority, status, estimate, created, title or needs`; status != 2 || !strings.Contains(stderr, want) {
		t.Errorf("xp backlog --sort age: error output %q, exit status %d; want %q and 2", stderr, status, want)
	}
}
