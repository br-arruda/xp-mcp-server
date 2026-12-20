package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const (
	earlierBuild = "0.8.0 (commit 0a0a0a0, built 2026-12-15T00:00:00Z)"
	thisBuild    = "0.9.0 (commit 1a2b3c4, built 2026-12-20T00:00:00Z)"
)

// asTheNextRelease makes this run a release that follows earlierBuild.
func asTheNextRelease(t *testing.T) { xp.BuiltAs(t, "0.9.0", "1a2b3c4", "2026-12-20T00:00:00Z") }

// installedByAnEarlierBuild makes the skill named name, and its agents, say that build installed them, and that
// update installs them again, as a build of before wrote them.
func installedByAnEarlierBuild(t *testing.T, home, name, build, update string) {
	t.Helper()
	args := []string{"setup", "--only", "skill"}
	if name != "xp" {
		args = append(args, "--skill-name", name)
	}
	mustInstall(t, args...)
	skill := filepath.Join(home, ".agents", "skills", name, "SKILL.md")
	content, err := os.ReadFile(skill)
	if err != nil {
		t.Fatal(err)
	}
	carried := "`xp " + strings.Join(args, " ") + "` updates this skill"
	earlier := strings.NewReplacer("Version of this skill: development build.", "Version of this skill: "+build+".", carried, "`"+update+"` updates this skill").
		Replace(string(content))
	mustWrite(t, skill, earlier)
	for _, agent := range agentFiles(home, name) {
		content, err := os.ReadFile(agent)
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(t, agent, strings.Replace(string(content), "# Installed by xp development build;", "# Installed by xp "+build+";", 1))
	}
}

func agentFiles(home, name string) []string {
	var files []string
	for _, role := range []string{"writer", "reviewer"} {
		files = append(files, filepath.Join(home, ".claude", "agents", name+"-"+role+".md"), filepath.Join(home, ".codex", "agents", name+"-"+role+".toml"))
	}
	return files
}

func assertTheAgentsAreOf(t *testing.T, home, name, build string) {
	t.Helper()
	for _, agent := range agentFiles(home, name) {
		if content, err := os.ReadFile(agent); err != nil || !strings.Contains(string(content), "# Installed by xp "+build+";") {
			t.Errorf("%s (%v) does not say it was installed by xp %s:\n%.300s", agent, err, build, content)
		}
	}
}

func TestTheFirstCommandOfAnotherBuildInstallsAgainTheSkillAndItsAgentsWithTheirNameAndSaysSoInOneLine(t *testing.T) {
	for _, earlier := range []struct{ name, update, now string }{
		{"xp", "xp setup --only skill", "xp setup --only skill"},
		{"xp-dev", "xp setup --only skill --skill-name xp-dev", "xp setup --only skill --skill-name xp-dev"},
		{"xp", "xp install skill", "xp setup --only skill"},
		{"xp-dev", "xp install skill --name xp-dev", "xp setup --only skill --skill-name xp-dev"},
	} {
		t.Run(earlier.update, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			installedByAnEarlierBuild(t, home, earlier.name, earlierBuild, earlier.update)
			asTheNextRelease(t)

			_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

			line := "xp: Updated the skill \"" + earlier.name + "\" and its agents, which were of xp " + earlierBuild + ", to xp " + thisBuild + "\n"
			if strings.Count(stderr, line) != 1 {
				t.Errorf("xp list projects after an update: error output %q, want the line %q once", stderr, line)
			}
			installed := filepath.Join(home, ".agents", "skills", earlier.name)
			skill, err := os.ReadFile(filepath.Join(installed, "SKILL.md"))
			for _, says := range []string{"\nname: " + earlier.name + "\n", "Version of this skill: " + thisBuild + ". ", "`" + earlier.now + "` updates this skill"} {
				if err != nil || !strings.Contains(string(skill), says) {
					t.Errorf("the installed skill (%v) does not say %q:\n%.900s", err, says, skill)
				}
			}
			if marker, err := os.ReadFile(filepath.Join(installed, ".installed-by-xp")); err != nil || string(marker) != thisBuild+"\n" {
				t.Errorf("the marker of the skill holds %q (%v), want %s", marker, err, thisBuild)
			}
			assertTheAgentsAreOf(t, home, earlier.name, thisBuild)
			if _, again, _ := runXP(t, t.TempDir(), "list", "projects"); strings.Contains(again, "Updated the skill") {
				t.Errorf("the next command said again %q", again)
			}
		})
	}
}

func TestOnlyTheSkillsThisProgramInstalledAreInstalledAgainAndNotByAskingForTheVersionOrForHelp(t *testing.T) {
	for _, left := range []struct {
		why, name, build, update string
		args                     []string
	}{
		{"a development build installed it", "xp", "development build (commit 0a0a0a0, tree clean)", "xp setup --only skill", []string{"list", "projects"}},
		{"another program installed it", "xp-dev", earlierBuild, "xp-dev setup --only skill --skill-name xp-dev", []string{"list", "projects"}},
		{"it updates another name", "xp", earlierBuild, "xp setup --only skill --skill-name other", []string{"list", "projects"}},
		{"the version is asked for", "xp", earlierBuild, "xp setup --only skill", []string{"--version"}},
		{"help is asked for", "xp", earlierBuild, "xp setup --only skill", []string{"--help"}},
		{"the help of a command is asked for", "xp", earlierBuild, "xp setup --only skill", []string{"list", "projects", "--help"}},
		{"the help of the server is asked for", "xp", earlierBuild, "xp setup --only skill", []string{"mcp", "--help"}},
	} {
		t.Run(left.why, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			installedByAnEarlierBuild(t, home, left.name, left.build, left.update)
			asTheNextRelease(t)
			before := snapshot(t, home)

			_, stderr, _ := runXP(t, t.TempDir(), left.args...)

			if strings.Contains(stderr, "skill") {
				t.Errorf("xp %s: error output %q, want nothing about the skill", strings.Join(left.args, " "), stderr)
			}
			assertUnchanged(t, before, snapshot(t, home))
		})
	}
}

// A test binary, as one built with -buildvcs=false, does not know its commit.
func TestABuildThatDoesNotKnowItsCommitInstallsNoSkillAgain(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installedByAnEarlierBuild(t, home, "xp", "development build (commit 0a0a0a0, tree clean)", "xp setup --only skill")
	before := snapshot(t, home)

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	if strings.Contains(stderr, "skill") {
		t.Errorf("xp list projects: error output %q, want nothing about the skill", stderr)
	}
	assertUnchanged(t, before, snapshot(t, home))
}

func TestWithNoSkillInstalledACommandInstallsNothing(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	asTheNextRelease(t)
	mustWrite(t, filepath.Join(home, ".agents", "skills", "another", "SKILL.md"), "---\nname: another\n---\nA skill of someone else.\n")
	before := snapshot(t, home)

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	if strings.Contains(stderr, "skill") {
		t.Errorf("xp list projects: error output %q, want nothing about a skill", stderr)
	}
	assertUnchanged(t, before, snapshot(t, home))
}

func TestASkillOfAnotherBuildWhoseLinkXPDidNotMakeIsLeftWithItsAgentsAndTheLineSaysHowToInstallIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installedByAnEarlierBuild(t, home, "xp", earlierBuild, "xp setup --only skill")
	asTheNextRelease(t)
	link := filepath.Join(home, ".claude", "skills", "xp")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(link, "SKILL.md"), "---\nname: xp\n---\nA skill of someone else.\n")
	before := snapshot(t, home)

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	line := "xp: the skill \"xp\" and its agents are of xp " + earlierBuild + ", and were not installed again: " + link + " is a folder that xp did not install"
	if !strings.Contains(stderr, line) || !strings.Contains(stderr, "--skill-name <name> installs the skill under another name\n") {
		t.Errorf("xp list projects: error output %q, want %q and how to install it under another name", stderr, line)
	}
	assertUnchanged(t, before, snapshot(t, home))
}

func TestAfterAnUpdateTheServerOnlySaysThatTheSkillIsOfAnotherVersionAndTheNextCommandInstallsItAgain(t *testing.T) {
	folder := t.TempDir()
	older, newer := filepath.Join(folder, "0.8.0", "xp"), filepath.Join(folder, "0.9.0", "xp")
	buildRelease(t, older, "0.8.0")
	buildRelease(t, newer, "0.9.0")
	session := startedBy(t, exec.Command(newer, "mcp"))
	home := os.Getenv("HOME")
	if _, stderr, status := runBuiltXPAt(t, older, "setup", "--only", "skill"); status != 0 {
		t.Fatalf("installing with xp 0.8.0 failed: %s", stderr)
	}
	skills := filepath.Join(home, ".agents")
	before := snapshot(t, skills)

	answer := callTool(t, session, "read_backlog", map[string]any{})

	notice := `the skill \"xp\" and its agents are of xp 0.8.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), not of this server, ` +
		`xp 0.9.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z): xp setup --only skill installs them again`
	if !strings.Contains(answer, notice) {
		t.Errorf("read_backlog answered %s, want %s in it", answer, notice)
	}
	assertUnchanged(t, before, snapshot(t, skills))

	_, stderr, _ := runBuiltXPAt(t, newer, "backlog")

	line := "xp: Updated the skill \"xp\" and its agents, which were of xp 0.8.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), " +
		"to xp 0.9.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)\n"
	if !strings.Contains(stderr, line) {
		t.Errorf("xp 0.9.0 backlog: error output %q, want %q", stderr, line)
	}
	if answer := callTool(t, session, "read_backlog", map[string]any{}); strings.Contains(answer, "skill") {
		t.Errorf("after the update read_backlog answered %s, want nothing about the skill", answer)
	}
}

func runBuiltXPAt(t *testing.T, built string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := exec.Command(built, args...)
	cmd.Dir = t.TempDir()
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
