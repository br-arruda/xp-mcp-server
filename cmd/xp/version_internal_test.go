package main

import (
	"strings"
	"testing"
)

func TestAReleaseBuildSaysItsVersionCommitAndDateOnOneLine(t *testing.T) {
	releasedAs(t, "0.3.0", "1a2b3c4", "2026-12-15T17:04:44Z")
	var stdout, stderr strings.Builder

	status := run("xp", []string{"--version"}, &stdout, &stderr)

	if want := "xp 0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)\n"; stdout.String() != want || stderr.Len() != 0 || status != 0 {
		t.Errorf("xp --version printed %q, error output %q, exit status %d; want %q, nothing and 0",
			stdout.String(), stderr.String(), status, want)
	}
}

func releasedAs(t *testing.T, releaseVersion, releaseCommit, releaseDate string) {
	t.Helper()
	saved := []string{version, commit, date}
	version, commit, date = releaseVersion, releaseCommit, releaseDate
	t.Cleanup(func() { version, commit, date = saved[0], saved[1], saved[2] })
}
