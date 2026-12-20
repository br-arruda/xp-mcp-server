package program_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// release puts at path a stand-in of xp that says it is of the version given, and counts in calls each time
// it is asked.
func release(t *testing.T, path, version, calls string) {
	t.Helper()
	next := path + ".next"
	script := "#!/bin/sh\necho asked >> " + calls + "\necho \"xp " + version + ", which writes the records up to model 2\"\n"
	if err := os.WriteFile(next, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	// As an installation does: a running binary cannot be written over, only replaced.
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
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
	path, calls := filepath.Join(folder, "xp"), filepath.Join(folder, "calls")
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

func TestAServerWhoseBinaryWasReplacedByTheSameBuildSaysNothing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	program.Use(program.Choice{})
	folder := t.TempDir()
	path, calls := filepath.Join(folder, "xp"), filepath.Join(folder, "calls")
	release(t, path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)", calls)
	t.Cleanup(program.StopWatchingSelf)
	program.WatchSelf(path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)")

	release(t, path, "0.8.0 (commit aaa, built 2026-12-18T04:27:51Z)", calls)

	if notices := program.Notices(); len(notices) > 0 {
		t.Errorf("the notices are %q, want none", notices)
	}
}
