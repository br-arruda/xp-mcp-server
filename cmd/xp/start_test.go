package main_test

import (
	"strings"
	"testing"
)

// Story 1 was started on desk, and laptop has not seen it.
func startedOnDesk(t *testing.T) (checkout string, on func(string)) {
	t.Helper()
	checkout, _, on = hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("desk")
	mustRun(t, checkout, "status", "--by", "ana", "1", "in_progress")
	on("laptop")
	return checkout, on
}

const startedOnDeskWarning = `story 1 (project feature-a) was already started on desk, by "ana", at `

func TestAStartThatAnotherHostAlreadyMadeIsNoSuccessAtTheCommandLine(t *testing.T) {
	checkout, _ := startedOnDesk(t)

	stdout, stderr, status := runBuiltXP(t, checkout, "status", "1", "in_progress")

	if stdout != "" || status != 1 || strings.Count(stderr, "\n") != 1 ||
		!strings.HasPrefix(stderr, "xp: Warning: "+startedOnDeskWarning) || !strings.HasSuffix(stderr, "in the tool\n") {
		t.Errorf("xp status printed %q and %q with exit status %d, want only the warning and 1", stdout, stderr, status)
	}
	if again, stderr, status := runBuiltXP(t, checkout, "backlog"); status != 0 || stderr != "" {
		t.Errorf("xp backlog printed %q and %q with exit status %d, want the warning given once", again, stderr, status)
	}
}

func TestAProgramReadsInAFieldOfItsOwnThatTheStartIsOfAnotherHost(t *testing.T) {
	for _, format := range []string{"json", "yaml"} {
		checkout, _ := startedOnDesk(t)

		stdout, stderr, status := runBuiltXP(t, checkout, "status", "--output", format, "1", "in_progress")

		started, _ := decodeOutput(t, format, stdout)["already_started"].([]any)
		if len(started) != 1 || stderr != "" || status != 1 {
			t.Fatalf("xp status --output %s printed %q and %q with exit status %d, want the field already_started and 1", format, stdout, stderr, status)
		}
		one, _ := started[0].(map[string]any)
		if notice, _ := one["notice"].(string); one["started_on"] != "desk" || one["started_by"] != "ana" || !strings.HasPrefix(notice, startedOnDeskWarning) {
			t.Errorf("already_started in %s = %v, want who has it", format, one)
		}
	}
}

func TestSyncWarnsOfAStartThatWasLost(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("desk")
	mustRun(t, checkout, "backlog")
	back := away(t, remote)
	if stdout, _, status := runBuiltXP(t, checkout, "status", "1", "in_progress"); status != 0 || stdout != "Story 1 of iteration 1 is now in_progress.\n" {
		t.Errorf("a start offline printed %q with exit status %d", stdout, status)
	}
	back()
	on("laptop")
	mustRun(t, checkout, "status", "1", "in_progress")
	on("desk")

	stdout, stderr, status := runBuiltXP(t, checkout, "sync")

	if want := "xp: Warning: story 1 (project feature-a) was already started on laptop, at "; status != 0 || !strings.HasPrefix(stderr, want) || !strings.Contains(stdout, "arrived") {
		t.Errorf("xp sync printed %q and %q with exit status %d, want the warning %q", stdout, stderr, status, want)
	}
}

func TestAnotherChangeOfAnItemWhoseStartWasLostIsASuccessWithTheWarning(t *testing.T) {
	checkout, remote, on := hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("desk")
	mustRun(t, checkout, "backlog")
	back := away(t, remote)
	if _, stderr, status := runBuiltXP(t, checkout, "status", "1", "in_progress"); status != 0 {
		t.Fatal(stderr)
	}
	back()
	on("laptop")
	mustRun(t, checkout, "status", "1", "in_progress")
	on("desk")

	stdout, stderr, status := runBuiltXP(t, checkout, "status", "1", "done")

	if status != 0 || stdout != "Story 1 of iteration 1 is now done.\n" || !strings.Contains(stderr, "was already started on laptop") {
		t.Errorf("xp status printed %q and %q with exit status %d, want the change, the warning and 0", stdout, stderr, status)
	}
}
