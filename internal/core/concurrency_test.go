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
)

const (
	writerCheckout = "XP_TEST_WRITER_CHECKOUT"
	writerStartAt  = "XP_TEST_WRITER_START_AT"
	writerRounds   = 50
)

func TestTwoProcessesWritingTheSameProjectAtOnceBothSucceed(t *testing.T) {
	home := isolateFromTheUser(t)
	checkout := newCheckout(t, "https://example.com/acme/sample.git")
	startAt := strconv.FormatInt(time.Now().Add(500*time.Millisecond).UnixNano(), 10)

	writers := make([]*exec.Cmd, 2)
	for i := range writers {
		writers[i] = exec.Command(os.Args[0], "-test.run=^TestWriterProcess$")
		writers[i].Stderr = os.Stderr
		writers[i].Env = append(os.Environ(), writerCheckout+"="+checkout, writerStartAt+"="+startAt)
		if err := writers[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, writer := range writers {
		if err := writer.Wait(); err != nil {
			t.Errorf("writer %d: %v", i, err)
		}
	}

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

// Not a test: the body of each writer process started by the test above.
func TestWriterProcess(t *testing.T) {
	checkout := os.Getenv(writerCheckout)
	if checkout == "" {
		t.Skip("runs only as a writer process")
	}
	startAt, err := strconv.ParseInt(os.Getenv(writerStartAt), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	workspace := openWorkspace(t, checkout)
	time.Sleep(time.Until(time.Unix(0, startAt)))
	for round := range writerRounds {
		if err := workspace.CreateProject("feature-a"); err != nil {
			fmt.Fprintf(os.Stderr, "round %d: %v\n", round, err)
			t.FailNow()
		}
	}
}
