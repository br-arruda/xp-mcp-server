package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const origin = "https://example.com/acme/sample.git"

func recordPath(path string) string {
	return filepath.Join(gittest.Home(), ".local/share/xp/acme/projects", filepath.FromSlash(path))
}

// createdOn is the day, on this host, that the item of that number was created, as the backlog shows it.
func createdOn(t *testing.T, checkout, number string) string {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := workspace.ReadItem(core.ItemName{Number: number})
	if err != nil {
		t.Fatal(err)
	}
	day, _, _ := strings.Cut(core.LocalTime(item.CreatedAt), " ")
	return day
}

func TestBacklogPrintsTheOpenBacklogOfTheOnlyProject(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "backlog")

	want := "# Project feature-a\n\n## Iteration 1: First\n\n0 of 1 done, 0 of 2 points done\n\n" +
		"| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 | S | normal | ready | 2 | " + createdOn(t, checkout, "1") + " | Story one | |\n"
	if unpadded(stdout) != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			stdout, stderr, status, want)
	}
}

func TestTheBacklogIsCheckedAgainstTheDayTheItemWasCreatedAlsoWhenTheDayChangedSince(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	story, err := workspace.ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	lastMoment := midnight.Add(-time.Millisecond)
	replaceInFile(t, recordPath("feature-a/stories/S001.md"), "created_at: "+story.CreatedAt, "created_at: "+lastMoment.UTC().Format("2006-01-02T15:04:05.000Z"))

	stdout := unpadded(mustRun(t, checkout, "backlog"))

	if day := createdOn(t, checkout, "1"); day != lastMoment.Format(time.DateOnly) {
		t.Errorf("the day the test expects for story 1 is %s, want %s, the day before the check when it was created", day, lastMoment.Format(time.DateOnly))
	}
	if row := "| 1 | S | normal | ready | 2 | " + createdOn(t, checkout, "1") + " | Story one | |\n"; !strings.HasSuffix(stdout, row) {
		t.Errorf("xp backlog printed\n%s\nwant it to end with %q", stdout, row)
	}
}

func TestBacklogOfAProjectWithoutOpenIterationsSaysSoWithExitStatusZero(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject(core.NewProject{Label: "feature-a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Title: "First"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CloseIteration(core.IterationClosing{Number: "1"}); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, status := runXP(t, checkout, "backlog")

	if want := "# Project feature-a\n\nThere is no open iteration in this project.\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
}

func TestBacklogFollowsTheProjectChoiceAndAcceptsTheProjectByItsLabel(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	_, stderr, status := runXP(t, checkout, "backlog")
	if want := "xp backlog: there is no project of this repository in the records of the organization \"acme\", which are in " + recordPath("") +
		"; if another machine has the records, bring them by naming their remote in " + filepath.Join(gittest.Home(), ".config", "xp", "config.toml") +
		", as https://github.com/br-arruda/xp-mcp-server#two-machines explains; otherwise create one\n"; stderr != want || status != 1 {
		t.Errorf("xp backlog without projects: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}

	projectWithAStory(t, checkout, "feature-a")
	workspace := projectWithAStory(t, checkout, "feature-b")
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-b", Title: "Only in b"}); err != nil {
		t.Fatal(err)
	}

	mustRun(t, checkout, "use", "--clear")

	stdout, stderr, status := runXP(t, checkout, "backlog")
	want := `xp backlog: there is more than one project in this repository; give --project, with one of "feature-a", "feature-b", or set the one of this folder with xp use <project>` + "\n"
	if stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp backlog with two projects: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}

	stdout, stderr, status = runXP(t, checkout, "backlog", "--project", "feature-b")
	if !strings.Contains(stdout, "Iteration 2: Only in b") || stderr != "" || status != 0 {
		t.Errorf("xp backlog --project feature-b: printed %q, error output %q, exit status %d; want its iteration 2",
			stdout, stderr, status)
	}
}

func TestWithRecordsUnderAnotherHostTheRefusalsNameTheFlagThatCreatesAProjectBesideThem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "create", "project", "feature-a")
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@work-alias:acme/sample.git")

	for _, args := range [][]string{{"backlog"}, {"create", "project", "feature-b"}} {
		stdout, stderr, status := runXP(t, checkout, args...)

		if stdout != "" || !strings.HasSuffix(stderr, "If they are not, create a project with --separate and another label\n") || status != 1 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, the flag at the end and 1", args, stdout, stderr, status)
		}
	}
	if stdout := mustRun(t, checkout, "create", "project", "--separate", "feature-b"); stdout != saysCreated(t, checkout, "feature-b")+"\n" {
		t.Errorf("xp create project --separate printed %q", stdout)
	}
}

func saysCreated(t *testing.T, checkout, project string) string {
	t.Helper()
	return "Project \"" + project + "\" created; it is now the default of " + topOf(t, checkout) + "."
}

func TestStatusChangesTheStatusOfAStoryAndConfirmsItInOneLine(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")

	started, stderr, status := runXP(t, checkout, "status", "1", "in_progress")
	if want := `Story 1 of iteration 1 is now in_progress.` + "\n"; started != want || stderr != "" || status != 0 {
		t.Errorf("xp status 1 1 in_progress: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			started, stderr, status, want)
	}
	discarded, stderr, status := runXP(t, checkout, "status", "--project", "feature-a", "--reason", "Replaced by 2", "1", "discarded")
	if want := `Story 1 of iteration 1 is now discarded.` + "\n"; discarded != want || stderr != "" || status != 0 {
		t.Errorf("xp status 1 1 discarded: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			discarded, stderr, status, want)
	}

	story, err := workspace.ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if story.Status != "discarded" || story.StartedAt == "" || story.DiscardReason != "Replaced by 2" {
		t.Errorf("story after xp status = %+v, want it started, then discarded with its reason", story)
	}
}

func TestStatusTakesWhoStartsTheStoryThroughTheFlagBy(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")

	started, stderr, status := runXP(t, checkout, "status", "--by", "agent 7", "1", "in_progress")
	_, again, _ := runXP(t, checkout, "status", "1", "in_progress")

	if want := `Story 1 of iteration 1 is now in_progress.` + "\n"; started != want || stderr != "" || status != 0 {
		t.Errorf("xp status --by: printed %q, error output %q, exit status %d; want %q, nothing and 0", started, stderr, status, want)
	}
	story, err := workspace.ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if story.StartedBy != "agent 7" {
		t.Errorf("story after xp status --by = %+v, want it started by \"agent 7\"", story)
	}
	who := `on laptop, by "agent 7", since ` + core.LocalTime(story.StartedAt)
	if want := `xp status: story 1 is already in progress ` + who + "; agree with who has it, or, with the yes of the person, take it over with xp status --take-over 1 in_progress, or with take_over in the tool\n"; again != want {
		t.Errorf("xp status of a story in progress: error output %q, want %q", again, want)
	}

	taken := mustRun(t, checkout, "status", "--take-over", "1", "in_progress")
	if want := "Story 1 of iteration 1 is now in_progress.\nIt was taken over from who had it " + who + ".\n"; taken != want {
		t.Errorf("xp status --take-over printed %q, want %q", taken, want)
	}
	_, stderr, _ = runXP(t, checkout, "status", "--take-over", "1", "done")
	if want := "xp status: --take-over applies only to the change to in_progress\n"; stderr != want {
		t.Errorf("xp status --take-over 1 done: error output %q, want %q", stderr, want)
	}
}

func TestOfTwoCommandsThatStartTheSameStoryAtOnceOneWinsAndTheOtherIsToldWhoHasIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	commands, outputs := make([]*exec.Cmd, 6), make([]strings.Builder, 6)
	for n := range commands {
		commands[n] = exec.Command(binary, "status", "1", "in_progress")
		commands[n].Dir, commands[n].Stdout, commands[n].Stderr = checkout, &outputs[n], &outputs[n]
		if err := commands[n].Start(); err != nil {
			t.Fatal(err)
		}
	}

	won := 0
	for n, command := range commands {
		if command.Wait() == nil {
			won++
		} else if !strings.HasPrefix(outputs[n].String(), "xp status: story 1 is already in progress on laptop, since ") {
			t.Errorf("a command that lost printed %q, want who has the story", outputs[n].String())
		}
	}

	if won != 1 {
		t.Errorf("%d commands started the story, want one", won)
	}
}

func TestStatusRefusesOnTheErrorOutputWithExitStatusOneNamingTheFlagForTheReasonOrTheFindings(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	projectWithAStory(t, checkout, "feature-b")
	mustRun(t, checkout, "use", "--clear")

	for _, refusal := range []struct {
		args []string
		want string
	}{
		{[]string{"status", "1", "done"},
			`there is more than one project in this repository; give --project, with one of "feature-a", "feature-b", or set the one of this folder with xp use <project>`},
		{[]string{"status", "--project", "feature-c", "1", "done"}, `project "feature-c" does not exist in the organization "acme"; its records would be in ` + recordPath("feature-c")},
		{[]string{"status", "--project", "feature-a", "9", "done"}, `story, spike or bug 9 does not exist in project "feature-a"`},
		{[]string{"status", "--project", "feature-a", "1", "discarded"}, `discarding a story needs --reason`},
		{[]string{"status", "--project", "feature-a", "--reason", "Shipped", "1", "done"},
			`--reason applies only to a discard`},
		{[]string{"status", "--project", "feature-a", "--findings", "It works.", "1", "done"},
			`--findings applies only to concluding a spike or a bug`},
		{[]string{"status", "--project", "feature-a", "--code", "spike/probe@1a2b3c4", "1", "done"}, `--code applies only to concluding a spike`},
		{[]string{"status", "--project", "feature-a", "2", "done"}, `concluding a spike needs --findings`},
		{[]string{"status", "--project", "feature-a", "--decisions", "none", "1", "done"},
			`concluding a story needs --result: in a few lines, what came out, with permalinks as the only evidence`},
		{[]string{"status", "--project", "feature-a", "--decisions", "none", "--result", "  ", "1", "done"},
			`concluding a story needs --result: in a few lines, what came out, with permalinks as the only evidence`},
		{[]string{"status", "--project", "feature-a", "--result", "It is kept.", "1", "done"},
			`concluding a story needs --decisions: each decision taken on the way, in a line or two, with its reason, or the word none when there were none`},
		{[]string{"status", "--project", "feature-a", "--decisions", "none", "--result", "https://example.com/acme/sample/tree/main", "1", "done"},
			`the link https://example.com/acme/sample/tree/main goes to "main", which may show another thing later; put there the full commit, of 40 characters`},
		{[]string{"status", "--project", "feature-a", "2", "discarded"}, `discarding a spike needs --reason`},
		{[]string{"status", "--project", "feature-a", "1", "finished"},
			`unknown story status "finished"; use one of "pending", "in_progress", "done", "discarded"`},
	} {
		stdout, stderr, status := runXP(t, checkout, refusal.args...)

		if want := "xp status: " + refusal.want + "\n"; stdout != "" || stderr != want || status != 1 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q and 1",
				refusal.args, stdout, stderr, status, want)
		}
	}
}

func TestAWrongUseOfTheCommandLinePrintsTheUsageAndTheReasonOnTheErrorOutputWithExitStatusTwo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for _, misuse := range []struct {
		args   []string
		reason string
	}{
		{[]string{"serve"}, `xp: unknown command "serve"`},
		{[]string{"mcp", "extra"}, "xp mcp: unexpected argument extra"},
		{[]string{"backlog", "extra"}, "xp backlog: unexpected argument extra"},
		{[]string{"setup", "--only", "skill", "extra"}, "xp setup: unexpected argument extra"},
		{[]string{"backlog", "--verbose"}, "xp backlog: flag provided but not defined: -verbose"},
		{[]string{"backlog", "--deleted"}, "xp backlog: flag provided but not defined: -deleted"},
		{[]string{"show", "task", "1"}, "xp show: needs <number>"},
		{[]string{"status", "story", "1", "done", "extra"}, "xp status: needs <number> <status>"},
		{[]string{"close", "1"}, `xp close: name the type of what to close, as in "close iteration <number>"`},
		{[]string{"close"}, `xp close: name the type of what to close, as in "close iteration <number>"`},
		{[]string{"list"}, "xp list: needs projects, iterations, items, stories, spikes, bugs, criteria or documents"},
		{[]string{"list", "tasks"}, `xp list: unknown kind "tasks"; use projects, iterations, items, stories, spikes, bugs, criteria or documents`},
		{[]string{"list", "projects", "--project", "feature-a"}, "xp list: flag provided but not defined: -project"},
		{[]string{"list", "items", "--deleted", "--status", "done"}, "xp list: --deleted lists every deleted one; it takes no other flag but --project, -A and --output"},
		{[]string{"list", "items", "--deleted", "--sort", "title"}, "xp list: --deleted lists every deleted one; it takes no other flag but --project, -A and --output"},
		{[]string{"list", "items", "--deleted", "--closed-since", "2026-12-17"}, "xp list: --deleted lists every deleted one; it takes no other flag but --project, -A and --output"},
		{[]string{"backlog", "--project"}, "xp backlog: flag needs an argument: -project"},
		{[]string{"status", "1"}, "xp status: needs <number> <status>"},
		{[]string{"status", "1", "done", "extra"}, "xp status: needs <number> <status>"},
		{[]string{"status", "--findings"}, "xp status: flag needs an argument: -findings"},
		{[]string{"status", "--reason"}, "xp status: flag needs an argument: -reason"},
		{[]string{"show"}, "xp show: needs <number>"},
		{[]string{"create"}, "xp create: needs project, iteration, story, spike or bug"},
		{[]string{"create", "task"}, `xp create: unknown kind "task"; use project, iteration, story, spike or bug`},
		{[]string{"create", "iteration"}, "xp create: needs <title>"},
	} {
		stdout, stderr, status := runXP(t, checkout, misuse.args...)

		if stdout != "" || status != 2 || !strings.HasPrefix(stderr, misuse.reason+"\n") ||
			!strings.Contains(stderr, "usage: xp ") || strings.Contains(stderr, "Usage of") {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q with the usage, and 2",
				misuse.args, stdout, stderr, status, misuse.reason)
		}
	}
}

func TestAnInvalidValueOfAFlagPrintsOnlyWhatIsWrongWithExitStatusTwo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"show", "--output", "xml", "1"}, `xp show: invalid value "xml" for flag -output: use text, json or yaml`},
		{[]string{"show", "iteration", "--output", "xml", "1"}, `xp show: invalid value "xml" for flag -output: use text, json or yaml`},
		{[]string{"list", "items", "--output", "xml"}, `xp list: invalid value "xml" for flag -output: use text, json, yaml, csv or tsv`},
		{[]string{"close", "iteration", "--output", "csv", "1"}, `xp close: invalid value "csv" for flag -output: the answer of this command is not a table; use text, json or yaml`},
		{[]string{"backlog", "--sort", "age"},
			`xp backlog: invalid value "age" for flag -sort: unknown column "age"; use number, type, iteration, priority, status, estimate, created, title, needs or tags; with -A, also project`},
		{[]string{"list", "items", "--sort", "age"},
			`xp list: invalid value "age" for flag -sort: unknown column "age"; use number, type, iteration, priority, status, estimate, created, title, needs or tags; with -A, also project`},
		{[]string{"backlog", "--type", "epic"}, `xp backlog: invalid value "epic" for flag -type: use story, spike or bug, or the letter S, K or B`},
		{[]string{"create", "story", "--points", "two", "Story"},
			`xp create: invalid value "two" for flag -points: use one of 1, 2, 3, 5, 8, 13 or 21`},
		{[]string{"show", "--deleted=perhaps", "1"}, `xp show: invalid boolean value "perhaps" for -deleted: parse error`},
		{[]string{"setup", "--skill-name", "a b"},
			`xp setup: --skill-name "a b" is not the name of a skill: up to 55 lower-case letters, digits and hyphens, starting with a letter or a digit and not ending in -backlog, -contract or -wave`},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != "" || stderr != run.want+"\n" || status != 2 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q and 2", run.args, stdout, stderr, status, run.want)
		}
	}
}

func TestBacklogAndStatusWorkFromASubdirectoryAndFromALinkedWorktree(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	subdirectory := filepath.Join(checkout, "docs", "notes")
	if err := os.MkdirAll(subdirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)

	confirmation, stderr, status := runXP(t, subdirectory, "status", "1", "in_progress")
	if !strings.Contains(confirmation, "is now in_progress") || stderr != "" || status != 0 {
		t.Errorf("xp status from a subdirectory: printed %q, error output %q, exit status %d", confirmation, stderr, status)
	}
	backlog, stderr, status := runXP(t, worktree, "backlog")
	if !strings.Contains(unpadded(backlog), "| 1 | S | normal | in progress | 2 |") || stderr != "" || status != 0 {
		t.Errorf("xp backlog from a linked worktree: printed %q, error output %q, exit status %d; want the story in progress",
			backlog, stderr, status)
	}
}

func TestOutsideAGitRepositoryOrWithoutAnOriginTheErrorSaysWhatIsMissing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	outside := t.TempDir()
	withoutOrigin := gittest.NewCheckout(t, "")

	for _, run := range []struct {
		dir     string
		args    []string
		missing string
	}{
		{outside, []string{"backlog"}, "is not inside a git repository"},
		{outside, []string{"status", "1", "done"}, "is not inside a git repository"},
		{withoutOrigin, []string{"backlog"}, `has no remote named "origin"`},
		{withoutOrigin, []string{"status", "1", "done"}, `has no remote named "origin"`},
	} {
		stdout, stderr, status := runXP(t, run.dir, run.args...)

		if stdout != "" || status != 1 || !strings.HasPrefix(stderr, "xp "+run.args[0]+": ") || !strings.Contains(stderr, run.missing) {
			t.Errorf("xp %v in %s: printed %q, error output %q, exit status %d; want an error saying it %s, and 1",
				run.args, run.dir, stdout, stderr, status, run.missing)
		}
	}
}

func TestShowPrintsAStoryOrASpikeOfTheChosenProjectWhole(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	projectWithAStory(t, checkout, "feature-b")

	story, stderr, status := runXP(t, checkout, "show", "--project", "feature-a", "1")
	if want := "# Story 1: Story one\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n- **File:** " + xp.Inline(recordPath("feature-a/stories/S001.md")) + "\n\n## Acceptance criteria\n\n- [x] It works.\n"; story != want || stderr != "" || status != 0 {
		t.Errorf("xp show 1: printed %q, error output %q, exit status %d; want %q, nothing and 0", story, stderr, status, want)
	}
	spike, stderr, status := runXP(t, checkout, "show", "--project", "feature-a", "2")
	if !strings.HasPrefix(spike, "# Spike 2: Spike one\n") || !strings.Contains(spike, "- **Time box:** 30min\n") || stderr != "" || status != 0 {
		t.Errorf("xp show S1: printed %q, error output %q, exit status %d; want the spike", spike, stderr, status)
	}
	_, stderr, status = runXP(t, checkout, "show", "--project", "feature-a", "9")
	if want := `xp show: story, spike or bug 9 does not exist in project "feature-a"` + "\n"; stderr != want || status != 1 {
		t.Errorf("xp show 9: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestCreateProjectAndCreateIterationCreateTheRecordsWithTheRefusalsOfTheTools(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	for _, run := range []struct {
		args, stdout, stderr []string
	}{
		{[]string{"create", "project", "feature-a"}, []string{saysCreated(t, checkout, "feature-a")}, nil},
		{[]string{"create", "iteration", "First"}, []string{`Iteration 1 created.`}, nil},
		{[]string{"create", "project", "feature-b"}, []string{saysCreated(t, checkout, "feature-b")}, nil},
		{[]string{"create", "iteration", "--project", "feature-b", "Second"}, []string{"In project feature-b:", `Iteration 1 created.`}, nil},
		{[]string{"create", "iteration", "Third"}, []string{"In project feature-b:", `Iteration 2 created.`}, nil},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		wantStdout, wantStderr, wantStatus := lines(run.stdout), lines(run.stderr), min(len(run.stderr), 1)
		if stdout != wantStdout || stderr != wantStderr || status != wantStatus {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, wantStdout, wantStderr, wantStatus)
		}
	}
	backlog, _, _ := runXP(t, checkout, "backlog", "--project", "feature-b")
	if !strings.Contains(backlog, "\n## Iteration 1: Second\n\n0 of 0 done, 0 of 0 points done\n") {
		t.Errorf("xp backlog --project feature-b printed %q, want the iteration created by xp create iteration", backlog)
	}
}

func TestCreateStoryAndCreateSpikeTakeTheFieldsOfTheDocumentAsFlagsWithTheRefusalsOfTheTools(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "First")

	for _, run := range []struct {
		args, stdout, stderr []string
	}{
		{[]string{"create", "story", "--iteration", "1", "--acceptance-criteria", "- It shows.\n- It edits.",
			"--points", "13", "--origin", "review", "Command line"},
			[]string{`Story 1 created in iteration 1.`}, nil},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainties", "Does it work?", "--time-box", "2h", "Worktrees"},
			[]string{`Spike 2 created in iteration 1.`}, nil},
		{[]string{"create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "--points", "4", "Four"}, nil,
			[]string{`xp create: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21`}},
		{[]string{"create", "story", "--iteration", "1", "No criteria"}, nil,
			[]string{`xp create: the story is missing the field "acceptance_criteria"`}},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainties", "Why?", "No time box"}, nil,
			[]string{`xp create: the spike is missing the field "time_box"`}},
		{[]string{"create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Elsewhere"}, nil,
			[]string{`xp create: iteration 2 does not exist in project "feature-a"`}},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		wantStdout, wantStderr, wantStatus := lines(run.stdout), lines(run.stderr), min(len(run.stderr), 1)
		if stdout != wantStdout || stderr != wantStderr || status != wantStatus {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, wantStdout, wantStderr, wantStatus)
		}
	}
	story, _, _ := runXP(t, checkout, "show", "1")
	want := "# Story 1: Command line\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 13\n- **Origin:** review\n" +
		"- **File:** " + xp.Inline(recordPath("feature-a/stories/S001.md")) + "\n\n## Acceptance criteria\n\n- [ ] It shows.\n- [ ] It edits.\n"
	if story != want {
		t.Errorf("xp show 1 printed %q, want %q", story, want)
	}
	spike, _, _ := runXP(t, checkout, "show", "2")
	want = "# Spike 2: Worktrees\n\n- **Iteration:** 1\n- **Status:** pending\n- **Time box:** 2h\n- **File:** " + xp.Inline(recordPath("feature-a/spikes/K002/README.md")) + "\n\n## Uncertainties\n\nDoes it work?\n"
	if spike != want {
		t.Errorf("xp show S1 printed %q, want %q", spike, want)
	}
}

func TestEditChangesOnlyTheGivenFields(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "First")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It shows.\n- It edits.",
		"--points", "2", "Command line")

	edited, stderr, status := runXP(t, checkout, "edit", "--title", "Terminal", "--acceptance-criteria", "- [x] It moves.", "--points", "3", "1")

	want := "# Story 1: Terminal\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 3\n- **File:** " + xp.Inline(recordPath("feature-a/stories/S001.md")) + "\n\n## Acceptance criteria\n\n- [x] It moves.\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit: printed %q, error output %q, exit status %d; want %q, nothing and 0", edited, stderr, status, want)
	}
	if shown, _, _ := runXP(t, checkout, "show", "1"); shown != want {
		t.Errorf("xp show after xp edit printed %q, want %q", shown, want)
	}
	refused := `xp edit: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21` + "\n"
	if stdout, stderr, status := runXP(t, checkout, "edit", "--points", "4", "1"); stdout != "" || stderr != refused || status != 1 {
		t.Errorf("xp edit --points 4: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, refused)
	}
	runXP(t, checkout, "status", "1", "in_progress")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	_, stderr, status = runXP(t, checkout, "edit", "--title", "Late", "1")
	if !strings.HasPrefix(stderr, `xp edit: story 1 is done since `) || status != 1 {
		t.Errorf("xp edit of a done story: error output %q, exit status %d; want the refusal of the core and 1", stderr, status)
	}
}

func TestMoveTakesAPendingItemToAnotherIterationWithTheRefusalsOfTheTool(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Story three")
	runXP(t, checkout, "create", "iteration", "Second")
	runXP(t, checkout, "status", "1", "in_progress")

	for _, run := range []struct {
		args, stdout, stderr []string
	}{
		{[]string{"move", "--iteration", "2", "2"}, []string{`Story 2 is now in iteration 2.`}, nil},
		{[]string{"move", "3"}, nil, []string{`xp move: moving a story needs --iteration`}},
		{[]string{"move", "--iteration", "2", "1"}, nil, []string{`xp move: story 1 is in progress on laptop, since `}},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		wantStdout, wantStderr, wantStatus := lines(run.stdout), lines(run.stderr), min(len(run.stderr), 1)
		if stdout != wantStdout || !strings.HasPrefix(stderr, strings.TrimSuffix(wantStderr, "\n")) || status != wantStatus {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, wantStdout, wantStderr, wantStatus)
		}
	}
	backlog, _, _ := runXP(t, checkout, "backlog")
	order := regexp.MustCompile(`(?m)^\| (\d) +\| S +\| normal`).FindAllStringSubmatch(backlog, -1)
	var numbers []string
	for _, match := range order {
		numbers = append(numbers, match[1])
	}
	if strings.Join(numbers, " ") != "1 3 2" {
		t.Errorf("xp backlog after the move printed %q, want 1 and 3 in iteration 1 and 2 in iteration 2", backlog)
	}
}

func TestCloseIterationClosesAnIterationAndAskingForAReasonNamesTheFlag(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "iteration", "Second")

	for _, run := range []struct {
		args   []string
		stdout string
		stderr string
	}{
		{[]string{"close", "iteration", "1"}, "", `xp close: iteration 1 still has open items: story 1 (pending); ` +
			"it closes only when each is done or discarded\n"},
		{[]string{"status", "--reason", "Replaced", "1", "discarded"}, `Story 1 of iteration 1 is now discarded.` + "\n", ""},
		{[]string{"close", "iteration", "1"}, "", "xp close: closing an iteration with a discarded item needs --reason: " +
			"what was not delivered and why, or that the discarded item was replaced by another\n"},
		{[]string{"close", "iteration", "--reason", "Story 1 was replaced", "1"}, `Iteration 1 is now closed, ended.` + "\n", ""},
		{[]string{"close", "iteration", "--project", "feature-a", "2"}, `Iteration 2 is now closed, finished.` + "\n", ""},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if stdout != run.stdout || stderr != run.stderr || status != min(len(run.stderr), 1) {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q and %q",
				run.args, stdout, stderr, status, run.stdout, run.stderr)
		}
	}
}

func lines(texts []string) string {
	if len(texts) == 0 {
		return ""
	}
	return strings.Join(texts, "\n") + "\n"
}

func projectWithAStory(t *testing.T, checkout, project string) core.Workspace {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject(core.NewProject{Label: project}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Project: project, Title: "First"}); err != nil {
		t.Fatal(err)
	}
	_, err = workspace.CreateStory(core.NewItem{
		Project: project, Iteration: "1", Title: "Story one", AcceptanceCriteria: "- [x] It works.", Points: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func addSpike(t *testing.T, workspace core.Workspace, project string) {
	t.Helper()
	_, err := workspace.CreateSpike(core.NewItem{
		Project: project, Iteration: "1", Title: "Spike one", Uncertainties: "Does it work?", TimeBox: "30min",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBacklogShowsTheTypeOfEachItemAndTheTimeBoxOfASpikeAndStatusConcludesASpikeWithItsFindings(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")

	backlog, stderr, status := runXP(t, checkout, "backlog")
	want := "# Project feature-a\n\n## Iteration 1: First\n\n0 of 2 done, 0 of 2 points done\n\n" +
		"| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 | S | normal | ready | 2 | " + createdOn(t, checkout, "1") + " | Story one | |\n" +
		"| 2 | K | normal | ready | 30min | " + createdOn(t, checkout, "2") + " | Spike one | |\n"
	if unpadded(backlog) != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want %q, nothing and 0", backlog, stderr, status, want)
	}

	concluded, stderr, status := runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "--findings", "It works.", "2", "done")
	if want := `Spike 2 of iteration 1 is now done.` + "\n"; concluded != want || stderr != "" || status != 0 {
		t.Errorf("xp status --findings: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			concluded, stderr, status, want)
	}
	spike, err := workspace.ReadItem(core.ItemName{Number: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if spike.Status != "done" || spike.Findings != "It works." {
		t.Errorf("spike after xp status --findings = %+v, want it done with its findings", spike)
	}
}

func runXP(t *testing.T, workingDir string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	// Chdir of the test keeps open, until the test ends, the folder that it leaves, which Windows then removes no more.
	if here, err := os.Getwd(); err != nil || here != workingDir {
		t.Chdir(workingDir)
	}
	var out, errOut strings.Builder
	status = xp.Run("xp", args, &out, &errOut)
	return out.String(), errOut.String(), status
}

func runBuiltXP(t *testing.T, workingDir string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := exec.Command(binary, args...)
	cmd.Dir = workingDir
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return out.String(), errOut.String(), exitError.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), 0
}

func TestAskingForHelpPrintsTheUsageOnTheStandardOutputWithExitStatusZero(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	for _, help := range []struct {
		args  []string
		usage string
		flags []string
	}{
		{[]string{"--help"}, "usage: xp <verb> [type] [flags] <number>\n", nil},
		{[]string{"-h"}, "usage: xp <verb> [type] [flags] <number>\n", nil},
		{[]string{"mcp", "--help"}, "usage: xp mcp\n", nil},
		{[]string{"backlog", "--help"}, "usage: xp backlog [flags]\n", []string{"-p", "-project", "-output", "-sort", "-type"}},
		{[]string{"check", "--help"}, "usage: xp check [flags]\nThe form of the decisions of the project is checked with \"xp check decisions <file>...\".\n", []string{"-project", "-output"}},
		{[]string{"check", "decisions", "--help"}, "usage: xp check decisions <file>...\n", nil},
		{[]string{"backlog", "-h"}, "usage: xp backlog [flags]\n", []string{"-p", "-project", "-output", "-sort", "-type"}},
		{[]string{"show", "--help"}, "usage: xp show [story|spike|bug] [flags] <number>\nAn iteration is shown with \"xp show iteration <number>\", " +
			"and where the records and each artifact of the project live, the language of the records and their sections with \"xp show settings\"; a document of the project with \"xp show document <name>\".\n",
			[]string{"-project", "-output", "-only", "-deleted"}},
		{[]string{"show", "document", "--help"}, "usage: xp show document [flags] <name>\n", []string{"-project", "-output"}},
		{[]string{"show", "settings", "--help"}, "usage: xp show settings [flags]\n", []string{"-project", "-output"}},
		{[]string{"create", "--help"}, "usage: xp <verb> [type] [flags] <number>\n", nil},
		{[]string{"list", "--help"}, "usage: xp <verb> [type] [flags] <number>\n", nil},
		{[]string{"close", "--help"}, "usage: xp <verb> [type] [flags] <number>\n", nil},
		{[]string{"search", "--help"}, "usage: xp search [flags] <words>\n", []string{"-project", "-output", "-status", "-type", "-tag"}},
		{[]string{"list", "projects", "--help"}, "usage: xp list projects [flags]\n", []string{"-output"}},
		{[]string{"list", "iterations", "--help"}, "usage: xp list iterations [flags]\n", []string{"-project", "-output", "-status"}},
		{[]string{"list", "items", "--help"}, "usage: xp list items [flags]\n", []string{"-project", "-output", "-iteration", "-status", "-deleted"}},
		{[]string{"list", "stories", "--help"}, "usage: xp list stories [flags]\n", []string{"-iteration", "-status", "-deleted"}},
		{[]string{"list", "spikes", "--help"}, "usage: xp list spikes [flags]\n", []string{"-iteration", "-status", "-deleted"}},
		{[]string{"show", "iteration", "--help"}, "usage: xp show iteration [flags] <number>\n", []string{"-project", "-output", "-only"}},
		{[]string{"create", "project", "--help"}, "usage: xp create project [flags] <label>\n", []string{"-output"}},
		{[]string{"create", "iteration", "--help"}, "usage: xp create iteration [flags] <title>\n", []string{"-project"}},
		{[]string{"create", "story", "--help"}, "usage: xp create story [flags] <title>\n",
			[]string{"-project", "-iteration", "-acceptance-criteria", "-points", "-priority", "-depends-on", "-origin"}},
		{[]string{"create", "spike", "--help"}, "usage: xp create spike [flags] <title>\n",
			[]string{"-project", "-iteration", "-uncertainties", "-time-box", "-priority", "-depends-on", "-origin"}},
		{[]string{"edit", "--help"}, "usage: xp edit [story|spike|bug] [flags] <number>\nWithout field flags it opens your editor on the whole file of the item, the fields on top and the text below, and writes what was saved. What is in the editor is in .drafts, in the folder of the records, until it is written. " +
			"All the items of an iteration, or of the project, are opened together, as a folder, with \"xp edit iteration <number>\" and \"xp edit project\". " +
			"The text alone of a story, a spike, a bug or an iteration is edited with \"xp edit text [story|spike|bug|iteration] <number>\", " +
			"where an artifact of the project lives with \"xp edit settings --storage <repository|local> --path <path> <artifact>\", " +
			"the language of the records with \"xp edit settings --mode <repository|user|fixed> [--language <name>] language\", " +
			"whether the work uses git worktrees with \"xp edit settings --mode <used|none> worktrees\", " +
			"whether the records are public with \"xp edit settings --mode <private|public> visibility\", " +
			"when the texts for others cite an item with \"xp edit settings --mode <when_public|always|never> citations\", " +
			"the heading of a section with \"xp edit settings --heading <text> <section>\", " +
			"and the programs that xp calls on this host are confirmed with \"xp edit settings --program <name>=<path>\".\n",
			[]string{"-project", "-title", "-acceptance-criteria", "-points", "-priority", "-depends-on", "-origin", "-uncertainties", "-time-box", "-code"}},
		{[]string{"edit", "text", "--help"}, "usage: xp edit text [story|spike|bug|iteration] [flags] <number>\n" +
			"Without --from it opens your editor on the text and writes what was saved. What is in the editor is in .drafts, in the folder of the records, until it is written.\n", []string{"-project", "-output", "-from", "-append"}},
		{[]string{"edit", "iteration", "--help"}, "usage: xp edit iteration [flags] <number>\nIt opens your editor on a copy of the folder", []string{"-project", "-output"}},
		{[]string{"edit", "project", "--help"}, "usage: xp edit project [flags]\nIt opens your editor on a copy of the folder", []string{"-project", "-output"}},
		{[]string{"edit", "settings", "--help"}, "usage: xp edit settings [flags] <artifact>|language|worktrees|visibility|citations|<section>\n",
			[]string{"-project", "-output", "-storage", "-path", "-mode", "-language", "-heading"}},
		{[]string{"move", "--help"}, "usage: xp move [story|spike|bug] [flags] <number>...\n", []string{"-project", "-iteration"}},
		{[]string{"close", "iteration", "--help"}, "usage: xp close iteration [flags] <number>\n", []string{"-project", "-reason"}},
		{[]string{"status", "--help"}, "usage: xp status [story|spike|bug] [flags] <number> <status>\n",
			[]string{"-project", "-reason", "-findings", "-code", "-by"}},
		{[]string{"delete", "--help"}, "usage: xp delete [story|spike|bug] [flags] <number>\n", []string{"-project", "-output"}},
		{[]string{"use", "--help"}, "usage: xp use [flags] [<project>]\nMakes the project, with its organization, the default of this folder", []string{"-output"}},
		{[]string{"recover", "--help"}, "usage: xp recover [story|spike|bug] [flags] <number> <status>\n", []string{"-project", "-output"}},
	} {
		stdout, stderr, status := runXP(t, checkout, help.args...)

		if !strings.HasPrefix(stdout, help.usage) || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0",
				help.args, stdout, stderr, status, help.usage)
		}
		if slices.Contains(help.flags, "-points") && !strings.Contains(stdout, "1, 2, 3, 5, 8, 13 or 21") {
			t.Errorf("xp %v printed %q, want the points described with their scale", help.args, stdout)
		}
		for _, flag := range help.flags {
			if !strings.Contains(stdout, "  "+flag+" ") && !strings.Contains(stdout, "  "+flag+"\n") {
				t.Errorf("xp %v printed %q, want the flag %s described", help.args, stdout, flag)
			}
		}
	}
}

func TestTheUsageAndTheErrorPrefixesShowTheNameTheProgramWasStartedWith(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	development := filepath.Join(t.TempDir(), standin.Named("xp-dev"))
	content, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(development, content, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()

	for _, run := range []struct {
		args       []string
		stderr     string
		withUsage  bool
		exitStatus int
	}{
		{nil, "usage: xp-dev <verb>", true, 2},
		{[]string{"serve"}, `xp-dev: unknown command "serve"` + "\n", true, 2},
		{[]string{"status", "1"}, "xp-dev status: needs <number> <status>\n", true, 2},
		{[]string{"backlog"}, "xp-dev backlog: ", false, 1},
	} {
		var stdout, stderr strings.Builder
		cmd := exec.Command(development, run.args...)
		cmd.Dir = outside
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()

		var exitError *exec.ExitError
		if !errors.As(err, &exitError) || exitError.ExitCode() != run.exitStatus || stdout.Len() != 0 ||
			!strings.HasPrefix(stderr.String(), run.stderr) ||
			strings.Contains(stderr.String(), "usage: xp-dev <verb>") != run.withUsage ||
			strings.Contains(stderr.String(), "usage: xp <") {
			t.Errorf("xp-dev %v: error = %v, printed %q, error output %q; want exit status %d and an error output starting with %q",
				run.args, err, stdout.String(), stderr.String(), run.exitStatus, run.stderr)
		}
	}
}

// unpadded has the tables of what was printed with no alignment, whose spaces depend on the widest cell.
func unpadded(printed string) string {
	printed = regexp.MustCompile(`-{3,} \|`).ReplaceAllString(printed, "--- |")
	return regexp.MustCompile(` +\|`).ReplaceAllString(printed, " |")
}
