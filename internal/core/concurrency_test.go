package core_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const (
	writerCheckout = "XP_TEST_WRITER_CHECKOUT"
	writerStartAt  = "XP_TEST_WRITER_START_AT"
	writerRounds   = "XP_TEST_WRITER_ROUNDS"
)

func TestTwoProcessesCreatingTheSameProjectAtOnceBothSucceed(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	runTwoWritersAtOnce(t, checkout, 1)

	assertOneProjectRecord(t, home)
}

func TestTwoProcessesWritingToAnExistingProjectAtOnceBothSucceed(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	if _, err := openWorkspace(t, checkout).CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}

	runTwoWritersAtOnce(t, checkout, 50)

	assertOneProjectRecord(t, home)
}

func runTwoWritersAtOnce(t *testing.T, checkout string, rounds int) {
	t.Helper()
	runTwoProcessesAtOnce(t, "TestWriterProcess", checkout, writerRounds+"="+strconv.Itoa(rounds))
}

func runTwoProcessesAtOnce(t *testing.T, body, checkout string, env ...string) []string {
	t.Helper()
	startAt := strconv.FormatInt(time.Now().Add(500*time.Millisecond).UnixNano(), 10)
	processes := make([]*exec.Cmd, 2)
	outputs := make([]strings.Builder, len(processes))
	for i := range processes {
		processes[i] = exec.Command(os.Args[0], "-test.run=^"+body+"$")
		processes[i].Stdout = &outputs[i]
		processes[i].Stderr = os.Stderr
		processes[i].Env = append(append(os.Environ(),
			writerCheckout+"="+checkout,
			writerStartAt+"="+startAt), env...)
		if err := processes[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	printed := make([]string, len(processes))
	for i, process := range processes {
		if err := process.Wait(); err != nil {
			t.Errorf("process %d: %v", i, err)
		}
		printed[i] = outputs[i].String()
	}
	return printed
}

func assertOneProjectRecord(t *testing.T, home string) {
	t.Helper()
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if projects := projectRecords(t, database); len(projects) != 1 {
		t.Errorf("project records = %+v, want exactly one", projects)
	}
	entries, err := os.ReadDir(filepath.Dir(database))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "xp.db") {
			t.Errorf("unexpected file left in the project folder: %s", entry.Name())
		}
	}
}

func TestTwoProcessesStartingTheSameStoryAtOnceOnlyOneSucceeds(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewStory{Iteration: "1", Label: "1", Title: "Wanted by both", Document: criteria()})

	printed := runTwoProcessesAtOnce(t, "TestStarterProcess", checkout)

	var started, refused int
	for _, output := range printed {
		switch {
		case strings.Contains(output, startedOutcome):
			started++
		case strings.Contains(output, refusedOutcome) && strings.Contains(output, `story "1" is already in_progress since`):
			refused++
		default:
			t.Errorf("a starter printed %q, want it started or refused because the story is already in progress", output)
		}
	}
	if started != 1 || refused != 1 {
		t.Errorf("started %d and refused %d, want exactly one of each", started, refused)
	}
}

const (
	startedOutcome = "outcome: started"
	refusedOutcome = "outcome: refused: "
)

// Not a test: the body of each starter process started by the test above.
func TestStarterProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a starter")
	_, err := workspace.ChangeStoryStatus(core.StatusChange{Iteration: "1", Label: "1", Status: "in_progress"})
	if err != nil {
		fmt.Println(refusedOutcome + err.Error())
		return
	}
	fmt.Println(startedOutcome)
}

func openWorkspaceAtStart(t *testing.T, role string) core.Workspace {
	t.Helper()
	checkout := os.Getenv(writerCheckout)
	if checkout == "" {
		t.Skip("runs only as " + role + " process")
	}
	startAt, err := strconv.ParseInt(os.Getenv(writerStartAt), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	workspace := openWorkspace(t, checkout)
	time.Sleep(time.Until(time.Unix(0, startAt)))
	return workspace
}

// Not a test: the body of each writer process started by the tests above.
func TestWriterProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a writer")
	rounds, err := strconv.Atoi(os.Getenv(writerRounds))
	if err != nil {
		t.Fatal(err)
	}
	for round := range rounds {
		if _, err := workspace.CreateProject("feature-a"); err != nil {
			fmt.Fprintf(os.Stderr, "round %d: %v\n", round, err)
			t.FailNow()
		}
	}
}
