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

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestBacklogPrintsTheOpenBacklogOfTheOnlyOpenProject(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "backlog")

	want := "Project feature-a\n\nIteration 1: First\n" +
		"  LABEL  TYPE   STATUS   ESTIMATE  TITLE\n" +
		"  1      story  pending  2         Story one\n" +
		"  0 done, 0 discarded\n\n" +
		"Closed iterations: 0\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			stdout, stderr, status, want)
	}
}

func TestBacklogOfAProjectWithoutOpenIterationsSaysSoAndCountsTheClosedOnesWithExitStatusZero(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CloseIteration(core.IterationClosing{Label: "1"}); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, status := runXP(t, checkout, "backlog")

	if want := "Project feature-a\n\nThere is no open iteration in this project.\nClosed iterations: 1\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
}

func TestBacklogFollowsTheProjectChoiceAndAcceptsTheProjectByItsLabel(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	_, stderr, status := runXP(t, checkout, "backlog")
	if want := "xp backlog: there is no open project in this repository; create one first\n"; stderr != want || status != 1 {
		t.Errorf("xp backlog without projects: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}

	projectWithAStory(t, checkout, "feature-a")
	workspace := projectWithAStory(t, checkout, "feature-b")
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-b", Label: "2", Title: "Only in b"}); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, status := runXP(t, checkout, "backlog")
	want := `xp backlog: there is more than one open project in this repository; give the label of one of "feature-a", "feature-b"` + "\n"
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

func TestStatusChangesTheStatusOfAStoryAndConfirmsItInOneLine(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")

	started, stderr, status := runXP(t, checkout, "status", "1", "in_progress")
	if want := `Story "1" of iteration "1" is now in_progress.` + "\n"; started != want || stderr != "" || status != 0 {
		t.Errorf("xp status 1 1 in_progress: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			started, stderr, status, want)
	}
	discarded, stderr, status := runXP(t, checkout, "status", "--project", "feature-a", "--reason", "Replaced by 2", "1", "discarded")
	if want := `Story "1" of iteration "1" is now discarded.` + "\n"; discarded != want || stderr != "" || status != 0 {
		t.Errorf("xp status 1 1 discarded: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			discarded, stderr, status, want)
	}

	story, err := workspace.ReadItem(core.ItemLabels{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if story.Status != "discarded" || story.StartedAt == "" || story.Document["discard_reason"] != "Replaced by 2" {
		t.Errorf("story after xp status = %+v, want it started, then discarded with its reason", story)
	}
}

func TestStatusTakesWhoStartsTheStoryThroughTheFlagBy(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")

	started, stderr, status := runXP(t, checkout, "status", "--by", "agent 7", "1", "in_progress")
	_, again, _ := runXP(t, checkout, "status", "1", "in_progress")

	if want := `Story "1" of iteration "1" is now in_progress.` + "\n"; started != want || stderr != "" || status != 0 {
		t.Errorf("xp status --by: printed %q, error output %q, exit status %d; want %q, nothing and 0", started, stderr, status, want)
	}
	story, err := workspace.ReadItem(core.ItemLabels{Label: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if story.StartedBy != "agent 7" {
		t.Errorf("story after xp status --by = %+v, want it started by \"agent 7\"", story)
	}
	if want := `xp status: story "1" is already in_progress since ` + story.StartedAt + ` by "agent 7"` + "\n"; again != want {
		t.Errorf("xp status of a story in progress: error output %q, want %q", again, want)
	}
}

func TestStatusRefusesOnTheErrorOutputWithExitStatusOneNamingTheFlagForTheReasonOrTheDiscovery(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	projectWithAStory(t, checkout, "feature-b")

	for _, refusal := range []struct {
		args []string
		want string
	}{
		{[]string{"status", "1", "done"},
			`there is more than one open project in this repository; give the label of one of "feature-a", "feature-b"`},
		{[]string{"status", "--project", "feature-c", "1", "done"}, `project "feature-c" does not exist in this repository`},
		{[]string{"status", "--project", "feature-a", "9", "done"}, `story or spike "9" does not exist in project "feature-a"`},
		{[]string{"status", "--project", "feature-a", "1", "discarded"}, `discarding a story needs --reason`},
		{[]string{"status", "--project", "feature-a", "--reason", "Shipped", "1", "done"},
			`--reason applies only to a discard`},
		{[]string{"status", "--project", "feature-a", "--discovery", "It works.", "1", "done"},
			`--discovery applies only to concluding a spike`},
		{[]string{"status", "--project", "feature-a", "S1", "done"}, `concluding a spike needs --discovery`},
		{[]string{"status", "--project", "feature-a", "S1", "discarded"}, `discarding a spike needs --reason`},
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
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	for _, misuse := range []struct {
		args   []string
		reason string
	}{
		{[]string{"serve"}, `xp: unknown command "serve"`},
		{[]string{"mcp", "extra"}, "xp mcp: unexpected argument extra"},
		{[]string{"backlog", "extra"}, "xp backlog: unexpected argument extra"},
		{[]string{"backlog", "--verbose"}, "xp backlog: flag provided but not defined: -verbose"},
		{[]string{"backlog", "--deleted"}, "xp backlog: flag provided but not defined: -deleted"},
		{[]string{"show", "task", "1"}, "xp show: needs <label>"},
		{[]string{"edit", "iteration", "1"}, `xp edit: "iteration" is a word of the command line, not a label`},
		{[]string{"status", "story", "1", "done", "extra"}, "xp status: needs <label> <status>"},
		{[]string{"close", "1"}, `xp close: name the type of what to close, as in "close iteration <label>"`},
		{[]string{"close"}, `xp close: name the type of what to close, as in "close iteration <label>"`},
		{[]string{"list"}, "xp list: needs projects, iterations, items, stories or spikes"},
		{[]string{"list", "tasks"}, `xp list: unknown kind "tasks"; use projects, iterations, items, stories or spikes`},
		{[]string{"list", "projects", "--project", "feature-a"}, "xp list: flag provided but not defined: -project"},
		{[]string{"list", "items", "--deleted", "--status", "done"}, "xp list: --deleted lists every deleted one; it takes neither --iteration nor --status"},
		{[]string{"backlog", "--project"}, "xp backlog: flag needs an argument: -project"},
		{[]string{"status", "1"}, "xp status: needs <label> <status>"},
		{[]string{"status", "1", "done", "extra"}, "xp status: needs <label> <status>"},
		{[]string{"status", "--discovery"}, "xp status: flag needs an argument: -discovery"},
		{[]string{"status", "--reason"}, "xp status: flag needs an argument: -reason"},
		{[]string{"show"}, "xp show: needs <label>"},
		{[]string{"show", "--output", "xml", "1"}, `xp show: invalid value "xml" for flag -output: use text, json or yaml`},
		{[]string{"backlog", "--output", "csv"}, `xp backlog: invalid value "csv" for flag -output: use text, json or yaml`},
		{[]string{"create"}, "xp create: needs project, iteration, story or spike"},
		{[]string{"create", "task"}, `xp create: unknown kind "task"; use project, iteration, story or spike`},
		{[]string{"create", "iteration", "1"}, "xp create: needs <label> <title>"},
		{[]string{"create", "story", "--points", "two", "1", "Story"},
			`xp create: invalid value "two" for flag -points: use one of 1, 2, 3, 5, 8, 13 or 21`},
	} {
		stdout, stderr, status := runXP(t, checkout, misuse.args...)

		if stdout != "" || status != 2 || !strings.HasPrefix(stderr, misuse.reason+"\n") ||
			!strings.Contains(stderr, "usage: xp ") || strings.Contains(stderr, "Usage of") {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q with the usage, and 2",
				misuse.args, stdout, stderr, status, misuse.reason)
		}
	}
}

func TestBacklogAndStatusWorkFromASubdirectoryAndFromALinkedWorktree(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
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
	if !strings.Contains(backlog, "  1      story  in_progress  2         Story one\n") || stderr != "" || status != 0 {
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
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	addSpike(t, projectWithAStory(t, checkout, "feature-a"), "feature-a")
	projectWithAStory(t, checkout, "feature-b")

	story, stderr, status := runXP(t, checkout, "show", "--project", "feature-a", "1")
	if want := "Story 1: Story one\nIteration: 1\nStatus: pending\nPoints: 2\nAcceptance criteria:\n  - It works.\n"; story != want || stderr != "" || status != 0 {
		t.Errorf("xp show 1: printed %q, error output %q, exit status %d; want %q, nothing and 0", story, stderr, status, want)
	}
	spike, stderr, status := runXP(t, checkout, "show", "--project", "feature-a", "S1")
	if !strings.HasPrefix(spike, "Spike S1: Spike one\n") || !strings.Contains(spike, "Time box: 30min\n") || stderr != "" || status != 0 {
		t.Errorf("xp show S1: printed %q, error output %q, exit status %d; want the spike", spike, stderr, status)
	}
	_, stderr, status = runXP(t, checkout, "show", "--project", "feature-a", "9")
	if want := `xp show: story or spike "9" does not exist in project "feature-a"` + "\n"; stderr != want || status != 1 {
		t.Errorf("xp show 9: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestCreateProjectAndCreateIterationCreateTheRecordsWithTheRefusalsOfTheTools(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	for _, run := range []struct {
		args, stdout, stderr []string
	}{
		{[]string{"create", "project", "feature-a"}, []string{`Project "feature-a" created.`}, nil},
		{[]string{"create", "iteration", "1", "First"}, []string{`Iteration "1" created.`}, nil},
		{[]string{"create", "iteration", "1", "Again"}, nil,
			[]string{`xp create: iteration "1" already exists in project "feature-a"`}},
		{[]string{"create", "project", "feature-b"}, []string{`Project "feature-b" created.`}, nil},
		{[]string{"create", "iteration", "--project", "feature-b", "2", "Second"}, []string{`Iteration "2" created.`}, nil},
		{[]string{"create", "iteration", "3", "Third"}, nil, []string{`xp create: there is more than one open project ` +
			`in this repository; give the label of one of "feature-a", "feature-b"`}},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		wantStdout, wantStderr, wantStatus := lines(run.stdout), lines(run.stderr), min(len(run.stderr), 1)
		if stdout != wantStdout || stderr != wantStderr || status != wantStatus {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, wantStdout, wantStderr, wantStatus)
		}
	}
	backlog, _, _ := runXP(t, checkout, "backlog", "--project", "feature-b")
	if !strings.Contains(backlog, "Iteration 2: Second\n") {
		t.Errorf("xp backlog --project feature-b printed %q, want the iteration created by xp create iteration", backlog)
	}
}

func TestCreateStoryAndCreateSpikeTakeTheFieldsOfTheDocumentAsFlagsWithTheRefusalsOfTheTools(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "1", "First")

	for _, run := range []struct {
		args, stdout, stderr []string
	}{
		{[]string{"create", "story", "--iteration", "1", "--criterion", "It shows.", "--criterion", "It edits.",
			"--points", "13", "--theme", "CLI", "--origin", "review", "7", "Command line"},
			[]string{`Story "7" created in iteration "1".`}, nil},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainty", "Does it work?", "--time-box", "2h", "S1", "Worktrees"},
			[]string{`Spike "S1" created in iteration "1".`}, nil},
		{[]string{"create", "story", "--iteration", "1", "--criterion", "It works.", "--points", "4", "8", "Four"}, nil,
			[]string{`xp create: the story field "points" is 4 and must be one of 1, 2, 3, 5, 8, 13 or 21`}},
		{[]string{"create", "story", "--iteration", "1", "8", "No criteria"}, nil,
			[]string{`xp create: the story document is missing the field "acceptance_criteria"`}},
		{[]string{"create", "spike", "--iteration", "1", "--uncertainty", "Why?", "S2", "No time box"}, nil,
			[]string{`xp create: the spike document is missing the field "time_box"`}},
		{[]string{"create", "story", "--iteration", "2", "--criterion", "It works.", "9", "Elsewhere"}, nil,
			[]string{`xp create: iteration "2" does not exist in project "feature-a"`}},
		{[]string{"create", "story", "--iteration", "1", "--criterion", "It works.", "S1", "Taken"}, nil,
			[]string{`xp create: spike "S1" already exists in iteration "1"`}},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		wantStdout, wantStderr, wantStatus := lines(run.stdout), lines(run.stderr), min(len(run.stderr), 1)
		if stdout != wantStdout || stderr != wantStderr || status != wantStatus {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, wantStdout, wantStderr, wantStatus)
		}
	}
	story, _, _ := runXP(t, checkout, "show", "7")
	want := "Story 7: Command line\nIteration: 1\nStatus: pending\nPoints: 13\nTheme: CLI\nOrigin: review\n" +
		"Acceptance criteria:\n  - It shows.\n  - It edits.\n"
	if story != want {
		t.Errorf("xp show 7 printed %q, want %q", story, want)
	}
	spike, _, _ := runXP(t, checkout, "show", "S1")
	want = "Spike S1: Worktrees\nIteration: 1\nStatus: pending\nTime box: 2h\nUncertainties:\n  - Does it work?\n"
	if spike != want {
		t.Errorf("xp show S1 printed %q, want %q", spike, want)
	}
}

func TestEditChangesOnlyTheGivenFieldsAndAListFlagReplacesTheWholeList(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "1", "First")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It shows.", "--criterion", "It edits.",
		"--points", "2", "--theme", "CLI", "7", "Command line")

	edited, stderr, status := runXP(t, checkout, "edit", "--title", "Terminal", "--criterion", "It moves.", "--points", "3", "7")

	want := "Story 7: Terminal\nIteration: 1\nStatus: pending\nPoints: 3\nTheme: CLI\nAcceptance criteria:\n  - It moves.\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit: printed %q, error output %q, exit status %d; want %q, nothing and 0", edited, stderr, status, want)
	}
	if shown, _, _ := runXP(t, checkout, "show", "7"); shown != want {
		t.Errorf("xp show after xp edit printed %q, want %q", shown, want)
	}
	refused := `xp edit: the story field "points" is 4 and must be one of 1, 2, 3, 5, 8, 13 or 21` + "\n"
	if stdout, stderr, status := runXP(t, checkout, "edit", "--points", "4", "7"); stdout != "" || stderr != refused || status != 1 {
		t.Errorf("xp edit --points 4: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, refused)
	}
	runXP(t, checkout, "status", "7", "in_progress")
	runXP(t, checkout, "status", "7", "done")
	_, stderr, status = runXP(t, checkout, "edit", "--title", "Late", "7")
	if !strings.HasPrefix(stderr, `xp edit: story "7" is done since `) || status != 1 {
		t.Errorf("xp edit of a done story: error output %q, exit status %d; want the refusal of the core and 1", stderr, status)
	}
}

func TestMoveReordersAnItemOrTakesAPendingOneToAnotherIterationWithTheRefusalsOfTheTool(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "2", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "3", "Story three")
	runXP(t, checkout, "create", "iteration", "2", "Second")
	runXP(t, checkout, "status", "1", "in_progress")

	for _, run := range []struct {
		args, stdout, stderr []string
	}{
		{[]string{"move", "--before", "1", "3"}, []string{`Story "3" is now before "1" in iteration "1".`}, nil},
		{[]string{"move", "--iteration", "2", "2"}, []string{`Story "2" is now at the end of iteration "2".`}, nil},
		{[]string{"move", "--before", "3", "3"}, nil, []string{`xp move: story "3" cannot go before itself`}},
		{[]string{"move", "--iteration", "2", "1"}, nil, []string{`xp move: story "1" is in_progress since `}},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		wantStdout, wantStderr, wantStatus := lines(run.stdout), lines(run.stderr), min(len(run.stderr), 1)
		if stdout != wantStdout || !strings.HasPrefix(stderr, strings.TrimSuffix(wantStderr, "\n")) || status != wantStatus {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, wantStdout, wantStderr, wantStatus)
		}
	}
	backlog, _, _ := runXP(t, checkout, "backlog")
	order := regexp.MustCompile(`(?m)^  (\d) +story`).FindAllStringSubmatch(backlog, -1)
	var labels []string
	for _, match := range order {
		labels = append(labels, match[1])
	}
	if strings.Join(labels, " ") != "3 1 2" {
		t.Errorf("xp backlog after the moves printed %q, want 3 and 1 in iteration 1 and 2 in iteration 2", backlog)
	}
}

func TestCloseIterationClosesAnIterationAndAskingForAReasonNamesTheFlag(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "iteration", "2", "Second")

	for _, run := range []struct {
		args   []string
		stdout string
		stderr string
	}{
		{[]string{"close", "iteration", "1"}, "", `xp close: iteration "1" still has open items: story "1" (pending); ` +
			"it closes only when each is done or discarded\n"},
		{[]string{"status", "--reason", "Replaced", "1", "discarded"}, `Story "1" of iteration "1" is now discarded.` + "\n", ""},
		{[]string{"close", "iteration", "1"}, "", "xp close: closing an iteration with a discarded item needs --reason: " +
			"what was not delivered and why, or that the discarded item was replaced by another\n"},
		{[]string{"close", "iteration", "--reason", "Story 1 was replaced", "1"}, `Iteration "1" is now closed, ended.` + "\n", ""},
		{[]string{"close", "iteration", "--project", "feature-a", "2"}, `Iteration "2" is now closed, finished.` + "\n", ""},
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
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Project: project, Label: "1", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	_, err = workspace.CreateStory(core.NewItem{
		Project: project, Iteration: "1", Label: "1", Title: "Story one",
		Document: map[string]any{"acceptance_criteria": []any{"It works."}, "points": float64(2)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func addSpike(t *testing.T, workspace core.Workspace, project string) {
	t.Helper()
	_, err := workspace.CreateSpike(core.NewItem{
		Project: project, Iteration: "1", Label: "S1", Title: "Spike one",
		Document: map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "30min"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBacklogShowsTheTypeOfEachItemAndTheTimeBoxOfASpikeAndStatusConcludesASpikeWithItsDiscovery(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")

	backlog, stderr, status := runXP(t, checkout, "backlog")
	want := "Project feature-a\n\nIteration 1: First\n" +
		"  LABEL  TYPE   STATUS   ESTIMATE  TITLE\n" +
		"  1      story  pending  2         Story one\n" +
		"  S1     spike  pending  30min     Spike one\n" +
		"  0 done, 0 discarded\n\n" +
		"Closed iterations: 0\n"
	if backlog != want || stderr != "" || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want %q, nothing and 0", backlog, stderr, status, want)
	}

	concluded, stderr, status := runXP(t, checkout, "status", "--discovery", "It works.", "S1", "done")
	if want := `Spike "S1" of iteration "1" is now done.` + "\n"; concluded != want || stderr != "" || status != 0 {
		t.Errorf("xp status --discovery: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			concluded, stderr, status, want)
	}
	spike, err := workspace.ReadItem(core.ItemLabels{Label: "S1"})
	if err != nil {
		t.Fatal(err)
	}
	if spike.Status != "done" || spike.Document["discovery"] != "It works." {
		t.Errorf("spike after xp status --discovery = %+v, want it done with its discovery", spike)
	}
}

func runXP(t *testing.T, workingDir string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	t.Chdir(workingDir)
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
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	for _, help := range []struct {
		args  []string
		usage string
		flags []string
	}{
		{[]string{"--help"}, "usage: xp <verb> [type] [flags] <label>\n", nil},
		{[]string{"-h"}, "usage: xp <verb> [type] [flags] <label>\n", nil},
		{[]string{"mcp", "--help"}, "usage: xp mcp\n", nil},
		{[]string{"backlog", "--help"}, "usage: xp backlog [flags]\n", []string{"-project", "-output"}},
		{[]string{"backlog", "-h"}, "usage: xp backlog [flags]\n", []string{"-project", "-output"}},
		{[]string{"show", "--help"}, "usage: xp show [story|spike] [flags] <label>\nAn iteration is shown with \"xp show iteration <label>\", " +
			"the text of a story, a spike or an iteration with \"xp show text [story|spike|iteration] <label>\", " +
			"and where each artifact of the project lives and the language of the records with \"xp show settings\".\n",
			[]string{"-project", "-output", "-deleted"}},
		{[]string{"show", "settings", "--help"}, "usage: xp show settings [flags]\n", []string{"-project", "-output"}},
		{[]string{"show", "text", "--help"}, "usage: xp show text [story|spike|iteration] [flags] <label>\n", []string{"-project", "-output", "-path"}},
		{[]string{"create", "--help"}, "usage: xp <verb> [type] [flags] <label>\n", nil},
		{[]string{"list", "--help"}, "usage: xp <verb> [type] [flags] <label>\n", nil},
		{[]string{"close", "--help"}, "usage: xp <verb> [type] [flags] <label>\n", nil},
		{[]string{"list", "projects", "--help"}, "usage: xp list projects [flags]\n", []string{"-output"}},
		{[]string{"list", "iterations", "--help"}, "usage: xp list iterations [flags]\n", []string{"-project", "-output", "-status"}},
		{[]string{"list", "items", "--help"}, "usage: xp list items [flags]\n", []string{"-project", "-output", "-iteration", "-status", "-deleted"}},
		{[]string{"list", "stories", "--help"}, "usage: xp list stories [flags]\n", []string{"-iteration", "-status", "-deleted"}},
		{[]string{"list", "spikes", "--help"}, "usage: xp list spikes [flags]\n", []string{"-iteration", "-status", "-deleted"}},
		{[]string{"show", "iteration", "--help"}, "usage: xp show iteration [flags] <label>\n", []string{"-project", "-output"}},
		{[]string{"create", "project", "--help"}, "usage: xp create project [flags] <label>\n", []string{"-output"}},
		{[]string{"create", "iteration", "--help"}, "usage: xp create iteration [flags] <label> <title>\n", []string{"-project"}},
		{[]string{"create", "story", "--help"}, "usage: xp create story [flags] <label> <title>\n",
			[]string{"-project", "-iteration", "-criterion", "-points", "-theme", "-origin"}},
		{[]string{"create", "spike", "--help"}, "usage: xp create spike [flags] <label> <title>\n",
			[]string{"-project", "-iteration", "-uncertainty", "-time-box"}},
		{[]string{"edit", "--help"}, "usage: xp edit [story|spike] [flags] <label>\nWithout field flags it opens $EDITOR on the title and the document as YAML. " +
			"The text of a story, a spike or an iteration is edited with \"xp edit text [story|spike|iteration] <label>\", " +
			"where an artifact of the project lives with \"xp edit settings --storage <repository|local> --path <path> <artifact>\", " +
			"and the language of the records with \"xp edit settings --mode <repository|user|fixed> [--language <name>] language\".\n",
			[]string{"-project", "-title", "-criterion", "-points", "-theme", "-origin", "-uncertainty", "-time-box"}},
		{[]string{"edit", "text", "--help"}, "usage: xp edit text [story|spike|iteration] [flags] <label>\n" +
			"Without --from it opens $EDITOR on the text and writes what was saved.\n", []string{"-project", "-output", "-from", "-append"}},
		{[]string{"edit", "settings", "--help"}, "usage: xp edit settings [flags] <artifact>|language\n",
			[]string{"-project", "-output", "-storage", "-path", "-mode", "-language"}},
		{[]string{"move", "--help"}, "usage: xp move [story|spike] [flags] <label>\nWith --iteration its text goes along to the folder of that " +
			"iteration; when the place there already holds a file, the move is refused and nothing moves.\n", []string{"-project", "-before", "-iteration"}},
		{[]string{"close", "iteration", "--help"}, "usage: xp close iteration [flags] <label>\n", []string{"-project", "-reason"}},
		{[]string{"status", "--help"}, "usage: xp status [story|spike] [flags] <label> <status>\n",
			[]string{"-project", "-reason", "-discovery", "-by"}},
		{[]string{"delete", "--help"}, "usage: xp delete [story|spike] [flags] <label>\n", []string{"-project", "-output"}},
		{[]string{"recover", "--help"}, "usage: xp recover [story|spike] [flags] <label> <status>\n", []string{"-project", "-output"}},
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
	development := filepath.Join(t.TempDir(), "xp-dev")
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
		{[]string{"status", "1"}, "xp-dev status: needs <label> <status>\n", true, 2},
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
