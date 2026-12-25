package main_test

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// stopAtTheCommit runs xp in another process, and answers its number once it changed the files and waits for its git to
// commit them, until it is let go on.
func stopAtTheCommit(t *testing.T, checkout string, args ...string) (process int, goOn func()) {
	t.Helper()
	stopped, let := make(chan struct{}), make(chan struct{})
	gittest.BeforeGit(t, "commit --quiet", func(call *standin.Call) standin.Then {
		close(stopped)
		for call.Sleep(10 * time.Millisecond) {
			select {
			case <-let:
				return standin.GoOn
			default:
			}
		}
		return standin.Exit(1)
	})
	cmd := exec.Command(binary, args...)
	cmd.Dir = checkout
	var output strings.Builder
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case <-stopped:
	case err := <-ended:
		t.Fatalf("xp %v ended before its commit: %v\n%s", args, err, output.String())
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return cmd.Process.Pid, func() {
		close(let)
		if err := <-ended; err != nil {
			t.Errorf("xp %v: %v\n%s", args, err, output.String())
		}
	}
}

func TestShowAnswersWithTheLastCommitAndSaysSoWhileAnotherXPIsInTheMiddleOfAWrite(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	whole := mustRun(t, checkout, "show", "1")
	process, goOn := stopAtTheCommit(t, checkout, "edit", "--title", "Half", "--acceptance-criteria", "- [ ] Half.", "1")

	stdout, stderr, status := runXP(t, checkout, "show", "1")

	if stdout != whole || status != 0 {
		t.Errorf("xp show 1: printed\n%s\nand exit status %d, want what was last committed\n%s", stdout, status, whole)
	}
	who := fmt.Sprintf("process %d (xp edit in acme/sample/feature-a) has held the lock", process)
	if !strings.HasPrefix(stderr, "xp: a write is in course in the records") || !strings.Contains(stderr, who) || strings.Count(stderr, "\n") != 1 {
		t.Errorf("xp show 1: error output %q, want one line that says that a write is in course, and %q", stderr, who)
	}
	stdout, stderr, status = runXP(t, checkout, "show", "--output", "json", "1")
	var shown struct {
		Title   string   `json:"title"`
		Notices []string `json:"reading_notices"`
	}
	if err := json.Unmarshal([]byte(stdout), &shown); err != nil || shown.Title != "Story one" || len(shown.Notices) != 1 || stderr != "" || status != 0 {
		t.Errorf("xp show --output json 1: printed %s (%v), error output %q, exit status %d; want the story with a notice", stdout, err, stderr, status)
	}
	goOn()
	if stdout := mustRun(t, checkout, "show", "1"); !strings.Contains(stdout, "Half") {
		t.Errorf("xp show 1 after the write: printed\n%s\nwant what was written", stdout)
	}
}
