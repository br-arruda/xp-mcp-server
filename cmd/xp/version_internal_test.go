package main

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestAReleaseBuildSaysItsVersionCommitAndDateOnOneLine(t *testing.T) {
	releasedAs(t, "0.3.0", "1a2b3c4", "2026-12-15T17:04:44Z")
	var stdout, stderr strings.Builder

	status := run("xp", []string{"--version"}, &stdout, &stderr)

	if want := "xp 0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), which writes the records up to model 3\n"; stdout.String() != want || stderr.Len() != 0 || status != 0 {
		t.Errorf("xp --version printed %q, error output %q, exit status %d; want %q, nothing and 0",
			stdout.String(), stderr.String(), status, want)
	}
}

func TestADevelopmentBuildSaysSoWithTheCommitAndWhetherTheTreeWasModified(t *testing.T) {
	vcs := func(modified string) *debug.BuildInfo {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs", Value: "git"}, {Key: "vcs.revision", Value: "1a2b3c4d5e"}, {Key: "vcs.modified", Value: modified},
		}}
	}
	for _, build := range []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"from a modified tree", vcs("true"), "development build (commit 1a2b3c4d5e, tree modified)"},
		{"from a clean tree", vcs("false"), "development build (commit 1a2b3c4d5e, tree clean)"},
		{"without version control information", &debug.BuildInfo{}, "development build"},
		{"without build information", nil, "development build"},
	} {
		if got := developmentDescription(build.info); got != build.want {
			t.Errorf("a development build %s says %q, want %q", build.name, got, build.want)
		}
	}
}

func TestABuildWithNoVersionGivenSaysItIsADevelopmentBuild(t *testing.T) {
	releasedAs(t, "", "", "")
	var stdout, stderr strings.Builder

	status := run("xp-dev", []string{"--version"}, &stdout, &stderr)

	if !strings.HasPrefix(stdout.String(), "xp-dev development build") || stderr.Len() != 0 || status != 0 {
		t.Errorf("xp-dev --version printed %q, error output %q, exit status %d; want a development build, nothing and 0",
			stdout.String(), stderr.String(), status)
	}
}

func TestVersionWithAnythingAfterItIsAWrongUse(t *testing.T) {
	releasedAs(t, "0.3.0", "1a2b3c4", "2026-12-15T17:04:44Z")
	for _, args := range [][]string{{"--version", "extra"}, {"--version", "--help"}} {
		var stdout, stderr strings.Builder

		status := run("xp", args, &stdout, &stderr)

		want := "xp --version: unexpected argument " + args[1] + "\nusage: xp <verb>"
		if status != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), want) {
			t.Errorf("xp %v printed %q, error output %q, exit status %d; want nothing, an error output starting with %q and 2",
				args, stdout.String(), stderr.String(), status, want)
		}
	}
}

func TestTheHelpMentionsVersion(t *testing.T) {
	var stdout, stderr strings.Builder

	run("xp", []string{"--help"}, &stdout, &stderr)

	if want := `Run "xp --version" to see which build of xp this is.`; !strings.Contains(stdout.String(), want) {
		t.Errorf("xp --help printed %q, want it to contain %q", stdout.String(), want)
	}
}

func releasedAs(t *testing.T, releaseVersion, releaseCommit, releaseDate string) {
	t.Helper()
	saved := []string{version, commit, date}
	version, commit, date = releaseVersion, releaseCommit, releaseDate
	t.Cleanup(func() { version, commit, date = saved[0], saved[1], saved[2] })
}
