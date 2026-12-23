package program_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// release puts at path a stand-in of xp that says it is of the version given, and counts in calls each time
// it is asked.
func release(t *testing.T, path, version, calls string) {
	t.Helper()
	next := standin.Put(t, path+".next")
	next.When("", func(call *standin.Call) standin.Then {
		before, _ := os.ReadFile(calls)
		if err := os.WriteFile(calls, append(before, "asked\n"...), 0o600); err != nil {
			t.Error(err)
		}
		call.Say("xp " + version + ", which writes the records up to model 2\n")
		return standin.Exit(0)
	})
	// As an installation does: a running binary cannot be written over, only replaced.
	next.MoveTo(path)
}

func timesAsked(t *testing.T, calls string) int {
	t.Helper()
	content, err := os.ReadFile(calls)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(content), "asked")
}

func TestAServerWhoseBinaryWasReplacedByAnotherVersionSaysInEachNoticeToRestartAndAsksTheNewOneOnce(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	program.Use(program.Choice{})
	folder := t.TempDir()
	path, calls := filepath.Join(folder, standin.Named("xp")), filepath.Join(folder, "calls")
	release(t, path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)", calls)
	t.Cleanup(program.StopWatchingSelf)
	program.WatchSelf(path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)")

	before := program.Notices()
	release(t, path, "0.9.0 (commit bbb, built 2026-12-20T10:00:00Z)", calls)
	first, second := program.Notices(), program.Notices()

	if len(before) > 0 || timesAsked(t, calls) != 1 {
		t.Errorf("before the replacement the notices are %q; the new binary was asked %d times, want once", before, timesAsked(t, calls))
	}
	want := "this server runs xp 0.8.0 (commit aaa, built 2026-12-18T04:27:51Z), and " + path +
		", which it was started from, is now xp 0.9.0 (commit bbb, built 2026-12-20T10:00:00Z); restart the assistant to use the new one"
	for _, notices := range [][]string{first, second} {
		if len(notices) != 1 || notices[0] != want {
			t.Errorf("the notices are %q, want only %q", notices, want)
		}
	}
}

func TestOnWindowsTheNoticeToRestartNamesTheBinaryAsThePersonCallsIt(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	program.Use(program.Choice{})
	folder := t.TempDir()
	path, calls := filepath.Join(folder, "XP.exe"), filepath.Join(folder, "calls")
	release(t, path, "0.8.0", calls)
	t.Cleanup(program.StopWatchingSelf)
	program.WatchSelf(path, "0.8.0")
	release(t, path, "0.9.0", calls)
	t.Cleanup(system.Pretend(true))

	want := "this server runs xp 0.8.0, and " + path + ", which it was started from, is now xp 0.9.0; restart the assistant to use the new one"
	if notices := program.Notices(); len(notices) != 1 || notices[0] != want {
		t.Errorf("the notices are %q, want only %q", notices, want)
	}
}

func TestAServerWhoseBinaryWasReplacedByTheSameBuildSaysNothing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	program.Use(program.Choice{})
	folder := t.TempDir()
	path, calls := filepath.Join(folder, standin.Named("xp")), filepath.Join(folder, "calls")
	release(t, path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)", calls)
	t.Cleanup(program.StopWatchingSelf)
	program.WatchSelf(path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)")

	release(t, path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)", calls)

	if notices := program.Notices(); len(notices) > 0 {
		t.Errorf("the notices are %q, want none", notices)
	}
}

func TestABinaryThatDoesNotAnswerHoldsOnlyTheAnswerThatAsksItAndOnlyUpToTheLimit(t *testing.T) {
	program.AskWithin(t, time.Second)
	path := standin.Program(t, filepath.Join(t.TempDir(), "xp"), func(call *standin.Call) standin.Then {
		call.Say("xp 0.8.0\n")
		return standin.Exit(0)
	})
	t.Cleanup(program.StopWatchingSelf)
	program.WatchSelf(path, "0.8.0")
	next := standin.Put(t, path+".next")
	next.When("", func(call *standin.Call) standin.Then {
		// What it started keeps the output open after the limit stops the binary itself.
		left := call.LeaveBehind(standin.Left{For: 20 * time.Second})
		t.Cleanup(func() {
			if started, err := os.FindProcess(left); err == nil {
				_ = started.Kill()
			}
		})
		call.Sleep(20 * time.Second)
		return standin.Exit(0)
	})
	next.MoveTo(path)

	start := time.Now()
	asking := make(chan time.Duration)
	go func() {
		program.Notices()
		asking <- time.Since(start)
	}()
	time.Sleep(200 * time.Millisecond)
	program.Notices()
	meanwhile := time.Since(start)

	if meanwhile > 500*time.Millisecond {
		t.Errorf("an answer while the new binary was asked took %v, want it not to wait", meanwhile)
	}
	asked := <-asking
	if asked > 3*time.Second {
		t.Errorf("the answer that asked the new binary took %v, want about the limit of 1s", asked)
	}
}
