package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// checkoutWithTwoProjects has in feature-a the story 1, in progress, and in feature-b the story 1 and the spike 2, in
// iteration 1, and the bug 3 in the backlog.
func checkoutWithTwoProjects(t *testing.T) string {
	t.Helper()
	checkout := checkoutWithProjects(t, "feature-a")
	addSpike(t, projectWithAStory(t, checkout, "feature-b"), "feature-b")
	mustRun(t, checkout, "create", "bug", "-p", "feature-b", "--priority", "high", "--tags", "cli", "It stops")
	mustRun(t, checkout, "status", "-p", "feature-a", "1", "in_progress")
	return checkout
}

func rowsOf(printed string) (rows []string) {
	for line := range strings.Lines(unpadded(printed)) {
		if strings.HasPrefix(line, "| ") && !strings.HasPrefix(line, "| ---") {
			rows = append(rows, strings.TrimSpace(line))
		}
	}
	return rows
}

func checkRows(t *testing.T, printed string, starts ...string) {
	t.Helper()
	rows := rowsOf(printed)
	if len(rows) != len(starts) {
		t.Fatalf("printed %q, want %d rows", printed, len(starts))
	}
	for n, start := range starts {
		if !strings.HasPrefix(rows[n], start) {
			t.Errorf("row %d is %q, want it to start with %q", n, rows[n], start)
		}
	}
}

func TestTheBacklogOfEveryProjectIsOneTableWithTheProjectOfEachItem(t *testing.T) {
	checkout := checkoutWithTwoProjects(t)
	mustRun(t, checkout, "use", "feature-a")

	printed := mustRun(t, checkout, "backlog", "-A")

	if !strings.HasPrefix(printed, "# Every project of this repository\n") || !strings.Contains(printed, "- feature-a#1: ") {
		t.Errorf("xp backlog -A printed %q, want its title and who has the item 1 of feature-a", printed)
	}
	checkRows(t, printed, "| PROJECT | NUMBER | TYPE | ITERATION |", "| feature-a | 1 | S | 1 |", "| feature-b | 1 | S | 1 |", "| feature-b | 2 | K | 1 |", "| feature-b | 3 | B | - |")
	checkRows(t, mustRun(t, checkout, "backlog", "-A", "--sort", "priority,type"), "| PROJECT |", "| feature-b | 3 |", "| feature-a | 1 |", "| feature-b | 1 |", "| feature-b | 2 |")
	checkRows(t, mustRun(t, checkout, "backlog", "-A", "--sort", "type,project"), "| PROJECT |", "| feature-a | 1 |", "| feature-b | 1 |", "| feature-b | 2 |", "| feature-b | 3 |")
	checkRows(t, mustRun(t, checkout, "backlog", "-A", "--type", "K"), "| PROJECT |", "| feature-b | 2 |")
	if none := mustRun(t, checkout, "backlog", "-A", "--tag", "docs"); !strings.Contains(none, "There is no open item with the tags docs in the projects of this repository.") {
		t.Errorf("xp backlog -A --tag docs printed %q", none)
	}
}

func TestTheBacklogOfEveryProjectSaysOfWhichOneItHasOnlyTheFirstItems(t *testing.T) {
	checkout := checkoutWithTwoProjects(t)
	for n := range 22 {
		mustRun(t, checkout, "create", "bug", "-p", "feature-a", fmt.Sprint("Bug ", n))
	}

	printed := mustRun(t, checkout, "backlog", "-A")

	if want := "Of project feature-a, 22 items are in no iteration, and only the first 20 are here; to see all, `xp list items -A --iteration backlog`."; !strings.Contains(printed, want) || len(rowsOf(printed)) != 1+1+20+3 {
		t.Errorf("xp backlog -A printed %q, want 20 of the 22 and %q", printed, want)
	}
	if all := rowsOf(mustRun(t, checkout, "list", "items", "-A", "--iteration", "backlog")); len(all) != 1+22+1 {
		t.Errorf("xp list items -A --iteration backlog has %d rows, want the 23 items", len(all)-1)
	}
	if sheet := mustRun(t, checkout, "backlog", "-A", "--output", "csv"); strings.Count(sheet, "\n") != 1+1+22+3 {
		t.Errorf("xp backlog -A --output csv printed %q, want every item", sheet)
	}
}

func TestTheListsAndTheSearchOfEveryProjectHaveAColumnOfTheProject(t *testing.T) {
	checkout := checkoutWithTwoProjects(t)
	mustRun(t, checkout, "create", "story", "-p", "feature-a", "--iteration", "1", "--acceptance-criteria", "- (client) It arrives.", "With a client")
	mustRun(t, checkout, "delete", "-p", "feature-b", "2")

	for _, list := range []struct {
		args   []string
		starts []string
	}{
		{[]string{"list", "items", "-A"}, []string{"| PROJECT | NUMBER |", "| feature-a | 1 |", "| feature-a | 2 |", "| feature-b | 1 |", "| feature-b | 3 |"}},
		{[]string{"list", "items", "-A", "--sort", "number"}, []string{"| PROJECT | NUMBER |", "| feature-a | 1 |", "| feature-b | 1 |", "| feature-a | 2 |", "| feature-b | 3 |"}},
		{[]string{"list", "stories", "-A", "--status", "in_progress"}, []string{"| PROJECT |", "| feature-a | 1 |"}},
		{[]string{"list", "items", "-A", "--deleted"}, []string{"| PROJECT | NUMBER |", "| feature-b | 2 |"}},
		{[]string{"list", "iterations", "-A"}, []string{"| PROJECT | NUMBER |", "| feature-a | 1 |", "| feature-b | 1 |"}},
		{[]string{"list", "documents", "-A"}, nil},
		{[]string{"search", "-A", "sto"}, []string{"| PROJECT | NUMBER |", "| feature-a | 1 |", "| feature-b | 1 |", "| feature-b | 3 |"}},
	} {
		printed := mustRun(t, checkout, list.args...)
		if !strings.HasPrefix(printed, "# Every project of this repository\n") {
			t.Errorf("xp %v printed %q, want its title", list.args, printed)
		}
		checkRows(t, printed, list.starts...)
	}
	if criteria := mustRun(t, checkout, "list", "criteria", "-A", "--client"); !strings.Contains(criteria, "Project feature-a, iteration 1, ready") {
		t.Errorf("xp list criteria -A printed %q, want the project of the item", criteria)
	}
	if backlog := mustRun(t, checkout, "backlog", "-A"); !strings.Contains(backlog, "`xp list criteria --client -A`") {
		t.Errorf("xp backlog -A printed %q, want the command that lists the validations of every project", backlog)
	}
	if none := mustRun(t, checkout, "search", "-A", "nowhere"); !strings.Contains(none, "in the projects of this repository.") {
		t.Errorf("xp search -A of nothing printed %q", none)
	}
}

func TestForAProgramEveryProjectHasTheAnswerItHasAloneAndATableTheColumnOfTheProject(t *testing.T) {
	checkout := checkoutWithTwoProjects(t)

	for _, args := range [][]string{{"backlog"}, {"list", "items"}, {"list", "iterations"}, {"list", "criteria"}, {"list", "documents"}, {"search", "story"}} {
		with := func(flags ...string) []string {
			if args[0] == "search" {
				return append(append([]string{"search"}, flags...), "story")
			}
			return append(append([]string{}, args...), flags...)
		}
		var every struct{ Projects []json.RawMessage }
		if err := json.Unmarshal([]byte(mustRun(t, checkout, with("-A", "--output", "json")...)), &every); err != nil || len(every.Projects) != 2 {
			t.Fatalf("xp %v -A --output json = %s, %v; want two projects", args, every.Projects, err)
		}
		for n, label := range []string{"feature-a", "feature-b"} {
			var got, want any
			alone := mustRun(t, checkout, with("-p", label, "--output", "json")...)
			if err := json.Unmarshal([]byte(alone), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(every.Projects[n], &got); err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("xp %v -A has of %s %v, want what it has alone, %v", args, label, got, want)
			}
		}
	}
	for _, args := range [][]string{{"backlog", "-A"}, {"list", "items", "-A"}, {"list", "iterations", "-A"}, {"search", "-A", "story"}} {
		sheet := strings.Split(mustRun(t, checkout, append([]string{args[0]}, append(args[1:len(args)-1:len(args)-1], "--output", "csv", args[len(args)-1])...)...), "\n")
		if !strings.HasPrefix(sheet[0], "project,number,") || !strings.HasPrefix(sheet[1], "feature-a,1,") {
			t.Errorf("xp %v --output csv = %q, want the column of the project first", args, sheet)
		}
	}
}

func TestOnlyWhatListsShowsEveryProjectAndOnlyWithWhatIsOfNoneOfThem(t *testing.T) {
	checkout := checkoutWithTwoProjects(t)

	for _, args := range [][]string{
		{"create", "iteration", "-A", "Second"}, {"create", "story", "-A", "Other"}, {"edit", "-A", "--title", "Other", "1"}, {"edit", "text", "-A", "1"},
		{"edit", "settings", "-A", "--mode", "none", "worktrees"}, {"move", "-A", "--iteration", "backlog", "1"}, {"status", "-A", "1", "done"},
		{"close", "iteration", "-A", "1"}, {"delete", "-A", "1"}, {"recover", "-A", "1", "pending"}, {"use", "-A"}, {"show", "-A", "1"},
	} {
		stdout, stderr, status := runXP(t, checkout, args...)
		if stdout != "" || status != 2 || !strings.HasPrefix(stderr, "xp "+args[0]+": -A shows every project") || strings.Contains(stderr, "usage:") {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want it refused with the reason alone and 2", args, stdout, stderr, status)
		}
	}
	for reason, args := range map[string][]string{
		"give only one of -A and --project": {"backlog", "-A", "-p", "feature-a"},
		"--iteration takes only backlog":    {"list", "items", "-A", "--iteration", "1"},
		"--only ":                           {"list", "items", "-A", "--only", "result"},
		"--sort project needs -A, for ":     {"list", "items", "--sort", "status,project"},
		"--sort project needs -A, ":         {"backlog", "--sort", "project"},
		"xp list projects has them all":     {"list", "projects", "-A"},
		"a number is of one project":        {"list", "criteria", "-A", "1"},
	} {
		if stdout, stderr, status := runXP(t, checkout, args...); stdout != "" || status != 2 || !strings.Contains(stderr, reason) {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q and 2", args, stdout, stderr, status, reason)
		}
	}
}

func TestEveryProjectOfARepositoryWithNoneIsRefusedAsOneIs(t *testing.T) {
	checkout := checkoutWithProjects(t)

	if _, stderr, status := runXP(t, checkout, "backlog", "-A"); status != 1 || !strings.Contains(stderr, "there is no project in this repository") {
		t.Errorf("xp backlog -A with no project: error output %q, exit status %d; want what to do and 1", stderr, status)
	}
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Labels(); err == nil {
		t.Error("Labels() of a repository with no project answered no error")
	}
}
