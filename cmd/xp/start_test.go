package main_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Story 1 was started on desk, and laptop sees it only after it starts the story too.
func startedOnDesk(t *testing.T) (checkout string, on func(string)) {
	t.Helper()
	checkout, remote, on := hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("desk")
	mustRun(t, checkout, "status", "--by", "ana", "--agent", "writer", "--worktree", "feature-a", "--branch", "feat/a", "1", "in_progress")
	on("laptop")
	gittest.ArrivesAtTheNextCommit(t, remote, 1)
	return checkout, on
}

const startedOnDeskWarning = `story 1 (project feature-a) was already started on desk, by "ana", agent "writer", worktree "feature-a", branch "feat/a", at `

func TestStatusTakesWhoHasTheItemAndTheListsShowIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	mustRun(t, checkout, "status", "--agent", "writer", "--worktree", "feature-a", "--branch", "feat/a", "1", "in_progress")

	const who = `on laptop, agent "writer", worktree "feature-a", branch "feat/a", since `
	for _, args := range [][]string{{"show", "1"}, {"backlog"}, {"show", "iteration", "1"}} {
		if printed := mustRun(t, checkout, args...); !strings.Contains(printed, who) {
			t.Errorf("xp %v printed\n%s\nwant %q in it", args, printed, who)
		}
	}
	if _, rows := readSheet(t, "csv", mustRun(t, checkout, "backlog", "--output", "csv")); rows[0]["agent"] != "writer" || rows[0]["worktree"] != "feature-a" || rows[0]["branch"] != "feat/a" {
		t.Errorf("the row of the story is %v, want who has it", rows[0])
	}
	_, stderr, status := runXP(t, checkout, "status", "--take-over", "--worktree", "/work/feature-a", "1", "in_progress")
	if want := `xp status: --worktree is "/work/feature-a", a path of this machine alone`; !strings.HasPrefix(stderr, want) || status != 1 {
		t.Errorf("xp status --worktree /work/feature-a: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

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
		if notice, _ := one["notice"].(string); one["started_on"] != "desk" || one["started_by"] != "ana" || one["branch"] != "feat/a" || !strings.HasPrefix(notice, startedOnDeskWarning) {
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
	back := gittest.TakeAway(t, remote)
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

// This host, desk, started story 1 offline, and laptop started it on the remote.
func startedOffline(t *testing.T) (checkout string) {
	t.Helper()
	var remote string
	var on func(string)
	checkout, remote, on = hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("desk")
	mustRun(t, checkout, "backlog")
	back := gittest.TakeAway(t, remote)
	if _, stderr, status := runBuiltXP(t, checkout, "status", "1", "in_progress"); status != 0 {
		t.Fatal(stderr)
	}
	back()
	on("laptop")
	mustRun(t, checkout, "status", "1", "in_progress")
	on("desk")
	return checkout
}

func TestAStartThatWasLostIsToldByTheCommandAfterTheOneThatWasInterrupted(t *testing.T) {
	for name, interrupted := range map[string]func(t *testing.T, checkout string){
		"a command": func(t *testing.T, checkout string) {
			if stdout, stderr, status := runBuiltXP(t, checkout, "backlog"); status == 0 || stdout+stderr != "" {
				t.Fatalf("the interrupted command printed %q and %q with exit status %d", stdout, stderr, status)
			}
		},
		"the server in a call": func(t *testing.T, checkout string) {
			process := exec.Command(binary, "mcp")
			process.Dir = checkout
			session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil).Connect(context.Background(), &mcp.CommandTransport{Command: process}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_backlog", Arguments: map[string]any{}}); err == nil {
				t.Fatal("the server was not interrupted")
			}
			_ = session.Close()
		},
	} {
		t.Run(name, func(t *testing.T) {
			checkout := startedOffline(t)
			// The command stops where Ctrl-C would stop it while it sends what it joined.
			t.Run("interrupted", func(t *testing.T) {
				gittest.BeforeGit(t, "push", interruptTheCaller(t))
				interrupted(t, checkout)
			})

			text := callTool(t, startServer(t, checkout), "read_item", map[string]any{"number": 1})
			_, stderr, _ := runBuiltXP(t, checkout, "backlog")

			if !strings.Contains(text, "was already started on laptop") || stderr != "" {
				t.Errorf("read_item answered %s and then xp backlog said %q, want the start that was lost told once", text, stderr)
			}
		})
	}
}

func TestANoticeThatCouldNotBeWrittenIsToldAgain(t *testing.T) {
	checkout := startedOffline(t)
	runToAFullOutput(t, checkout, false, "backlog")
	runToAFullOutput(t, checkout, true, "backlog", "--output", "json")

	if _, stderr, _ := runBuiltXP(t, checkout, "backlog"); !strings.Contains(stderr, "was already started on laptop") {
		t.Errorf("xp backlog said %q, want the warning that the others could not write", stderr)
	}
}

func TestAnotherChangeOfAnItemWhoseStartWasLostIsASuccessWithTheWarning(t *testing.T) {
	checkout := startedOffline(t)

	stdout, stderr, status := runBuiltXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")

	if status != 0 || stdout != "Story 1 of iteration 1 is now done.\n" || !strings.Contains(stderr, "was already started on laptop") {
		t.Errorf("xp status printed %q and %q with exit status %d, want the change, the warning and 0", stdout, stderr, status)
	}
}

func TestAStartSeesWhoHasTheItemNowHoweverRecentTheLastFetchIs(t *testing.T) {
	checkout, _, on := hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("desk")
	mustRun(t, checkout, "backlog")
	on("laptop")
	mustRun(t, checkout, "status", "1", "in_progress")
	on("desk")

	stdout, stderr, status := runBuiltXP(t, checkout, "status", "1", "in_progress")
	if stdout != "" || status != 1 || !strings.Contains(stderr, "story 1 is already in progress on laptop") || strings.Contains(stderr, "Warning") {
		t.Errorf("xp status printed %q and %q with exit status %d, want it refused", stdout, stderr, status)
	}
	on("laptop")
	mustRun(t, checkout, "status", "1", "pending")
	on("desk")
	stdout, stderr, status = runBuiltXP(t, checkout, "status", "--take-over", "1", "in_progress")
	if stdout != "Story 1 of iteration 1 is now in_progress.\n" || stderr != "" || status != 0 {
		t.Errorf("a take over printed %q and %q with exit status %d, want the story started, and taken from nobody", stdout, stderr, status)
	}
}

func TestAHostOfAnotherMachineReachesNoTerminalAsACommandInAMessage(t *testing.T) {
	// A terminal of which nothing is known, as the one of a CI, is still read by a person.
	t.Setenv("TERM", "")
	checkout, remote, on := hosts(t)
	on("laptop")
	mustRun(t, checkout, "create", "project", "feature-a")
	mustRun(t, checkout, "create", "iteration", "First")
	createStory(t, checkout, "One")
	on("other\x1b]0;PWNED\a")
	mustRun(t, checkout, "status", "1", "in_progress")
	on("laptop")
	gittest.ArrivesAtTheNextCommit(t, remote, 1)

	seen, status := atATerminal(t, checkout, "", "status 1 in_progress")

	if status != 1 || strings.Contains(seen, "\x1b]0;") || !strings.Contains(seen, "other␛]0;PWNED␇") {
		t.Errorf("at a terminal xp status printed %q with exit status %d, want the host shown and not obeyed", seen, status)
	}
	if _, stderr, _ := runBuiltXP(t, checkout, "status", "1", "in_progress"); !strings.Contains(stderr, "other\x1b]0;PWNED\a") {
		t.Errorf("in a pipe xp status printed %q, want the bytes of the host as they are", stderr)
	}
}
