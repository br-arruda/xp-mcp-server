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
	startAt := strconv.FormatInt(time.Now().Add(500*time.Millisecond).UnixNano(), 10)
	writers := make([]*exec.Cmd, 2)
	for i := range writers {
		writers[i] = exec.Command(os.Args[0], "-test.run=^TestWriterProcess$")
		writers[i].Stderr = os.Stderr
		writers[i].Env = append(os.Environ(),
			writerCheckout+"="+checkout,
			writerStartAt+"="+startAt,
			writerRounds+"="+strconv.Itoa(rounds))
		if err := writers[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, writer := range writers {
		if err := writer.Wait(); err != nil {
			t.Errorf("writer %d: %v", i, err)
		}
	}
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

// Not a test: the body of each writer process started by the tests above.
func TestWriterProcess(t *testing.T) {
	checkout := os.Getenv(writerCheckout)
	if checkout == "" {
		t.Skip("runs only as a writer process")
	}
	startAt, err := strconv.ParseInt(os.Getenv(writerStartAt), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	rounds, err := strconv.Atoi(os.Getenv(writerRounds))
	if err != nil {
		t.Fatal(err)
	}
	workspace := openWorkspace(t, checkout)
	time.Sleep(time.Until(time.Unix(0, startAt)))
	for round := range rounds {
		if _, err := workspace.CreateProject("feature-a"); err != nil {
			fmt.Fprintf(os.Stderr, "round %d: %v\n", round, err)
			t.FailNow()
		}
	}
}
