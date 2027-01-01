package main_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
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
			// The builds before the contract skill and the wave skill installed neither.
			for _, folder := range []string{".agents", ".claude"} {
				for _, ending := range []string{"-contract", "-wave"} {
					if err := os.RemoveAll(filepath.Join(home, folder, "skills", earlier.name+ending)); err != nil {
						t.Fatal(err)
					}
				}
			}
			asTheNextRelease(t)

			_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

			line := "xp: Updated the skill \"" + earlier.name + "\", the small skills \"" + earlier.name + "-backlog\", \"" + earlier.name + "-contract\" and \"" + earlier.name + "-wave\" and its agents, which were of xp " + earlierBuild + ", to xp " + thisBuild + "\n"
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
			for _, ending := range smallSkills {
				if marker, err := os.ReadFile(filepath.Join(installed+ending, ".installed-by-xp")); err != nil || string(marker) != thisBuild+"\n" {
					t.Errorf("the marker of the skill %s holds %q (%v), want %s", earlier.name+ending, marker, err, thisBuild)
				}
				if small, err := os.ReadFile(filepath.Join(installed+ending, "SKILL.md")); err != nil || string(small) != smallSkillOf(t, "xp", earlier.name, ending) {
					t.Errorf("the skill %s installed again (%v) is\n%s\nwant it named after the skill, with the server named xp", earlier.name+ending, err, small)
				}
			}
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
		{"a later release installed it", "xp", "0.10.0 (commit 0a0a0a0, built 2026-12-25T00:00:00Z)", "xp setup --only skill", []string{"list", "projects"}},
		{"a later release candidate installed it", "xp", "0.9.1-rc.1 (commit 0a0a0a0, built 2026-12-25T00:00:00Z)", "xp setup --only skill", []string{"list", "projects"}},
		{"the same release, built again, installed it", "xp", "0.9.0 (commit 0a0a0a0, built 2026-12-19T00:00:00Z)", "xp setup --only skill", []string{"list", "projects"}},
		{"only the hooks are set up", "xp", earlierBuild, "xp setup --only skill", []string{"setup", "--only", "hooks"}},
		{"the form of the decisions is checked", "xp", earlierBuild, "xp setup --only skill", []string{"check", "decisions", "none.md"}},
		{"only the hooks are set up, in one argument", "xp", earlierBuild, "xp setup --only skill", []string{"setup", "--only=hooks"}},
		{"only the hooks are set up, with one dash", "xp", earlierBuild, "xp setup --only skill", []string{"setup", "-only", "hooks"}},
		{"only the hooks are set up, with one dash in one argument", "xp", earlierBuild, "xp setup --only skill", []string{"setup", "-only=hooks"}},
	} {
		for _, onWindows := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, on Windows %t", left.why, onWindows), func(t *testing.T) {
				t.Cleanup(system.Pretend(onWindows))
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
}

// A test binary, as one built with -buildvcs=false, does not know its commit.
func TestABuildThatDoesNotKnowItsCommitInstallsNoSkillAgain(t *testing.T) {
	for _, onWindows := range []bool{false, true} {
		t.Cleanup(system.Pretend(onWindows))
		home := gittest.IsolateOnANewHost(t)
		installedByAnEarlierBuild(t, home, "xp", "development build (commit 0a0a0a0, tree clean)", "xp setup --only skill")
		before := snapshot(t, home)

		_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

		if strings.Contains(stderr, "skill") {
			t.Errorf("on Windows %t, xp list projects: error output %q, want nothing about the skill", onWindows, stderr)
		}
		assertUnchanged(t, before, snapshot(t, home))
	}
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
	// On Windows the place holds a copy, which is taken away as the link is.
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(link, "SKILL.md"), "---\nname: xp\n---\nA skill of someone else.\n")
	before := snapshot(t, home)

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	line := "xp: the skill \"xp\", the small skills \"xp-backlog\", \"xp-contract\" and \"xp-wave\" and its agents are of xp " + earlierBuild + ", and were not installed again: " + link + " is a folder that xp did not install"
	if !strings.Contains(stderr, line) || !strings.Contains(stderr, "--skill-name <name> installs the skill under another name\n") {
		t.Errorf("xp list projects: error output %q, want %q and how to install it under another name", stderr, line)
	}
	assertUnchanged(t, before, snapshot(t, home))
}

// The two releases are built once for the tests that need them, which take a few seconds each to build.
var (
	releasesBuilt          sync.Once
	olderBuilt, newerBuilt string
)

func twoReleases(t *testing.T) (older, newer string) {
	t.Helper()
	releasesBuilt.Do(func() {
		folder := filepath.Join(filepath.Dir(binary), "releases")
		olderBuilt, newerBuilt = filepath.Join(folder, "0.8.0", standin.Named("xp")), filepath.Join(folder, "0.9.0", standin.Named("xp"))
		buildRelease(t, olderBuilt, "0.8.0")
		buildRelease(t, newerBuilt, "0.9.0")
	})
	if _, err := os.Stat(newerBuilt); err != nil {
		t.Fatalf("the releases were not built: %v", err)
	}
	return olderBuilt, newerBuilt
}

// As an assistant does, which runs several commands at once.
func TestCommandsRunAtOnceAfterAnUpdateInstallTheSkillAgainOnceAndLeaveItWhole(t *testing.T) {
	older, newer := twoReleases(t)
	for trial := range 5 {
		home := gittest.IsolateOnANewHost(t)
		if _, stderr, status := runBuiltXPAt(t, older, "setup", "--only", "skill"); status != 0 {
			t.Fatalf("installing with xp 0.8.0 failed: %s", stderr)
		}
		errorOutputs := make([]string, 10)
		var runs sync.WaitGroup
		for run := range errorOutputs {
			runs.Go(func() { _, errorOutputs[run], _ = runBuiltXPAt(t, newer, "list", "projects") })
		}
		runs.Wait()

		all := strings.Join(errorOutputs, "")
		if strings.Count(all, "xp: Updated the skill \"xp\"") != 1 || strings.Count(all, "skill") != 2 {
			t.Errorf("trial %d: the runs at once said %q, want the skill updated by one of them, and nothing else about it", trial, all)
		}
		installed := filepath.Join(home, ".agents", "skills")
		if marker, err := os.ReadFile(filepath.Join(installed, "xp", ".installed-by-xp")); err != nil || !strings.HasPrefix(string(marker), "0.9.0 ") {
			t.Errorf("trial %d: the marker of the skill holds %q (%v), want xp 0.9.0", trial, marker, err)
		}
		if folders := foldersIn(t, installed); !slices.Equal(folders, foldersOfTheSkill("xp")) {
			t.Errorf("trial %d: the folder of the skills holds the folders %v, want only the skill xp and its small skills", trial, folders)
		}
	}
}

func TestAfterAnUpdateTheServerOnlySaysThatTheSkillIsOfAnotherVersionAndTheNextCommandInstallsItAgain(t *testing.T) {
	older, newer := twoReleases(t)
	session := startedBy(t, exec.Command(newer, "mcp"))
	home := gittest.Home()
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

	line := "xp: Updated the skill \"xp\", the small skills \"xp-backlog\", \"xp-contract\" and \"xp-wave\" and its agents, which were of xp 0.8.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), " +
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

func TestOnWindowsTheNextCommandReplacesACopyOfTheSkillThatIsBehindTheOneOfTheAgents(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	asTheNextRelease(t)
	t.Cleanup(system.Pretend(true))
	installed, copied := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	mustInstall(t, "setup", "--only", "skill")
	for _, place := range []string{copied, copied + "-backlog", copied + "-contract", copied + "-wave"} {
		mustWrite(t, filepath.Join(place, ".installed-by-xp"), earlierBuild+"\n")
	}
	mustWrite(t, filepath.Join(copied, "references", "left-the-skill.md"), "a reference an earlier build carried\n")

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	if !strings.Contains(stderr, "xp: Updated the skill \"xp\", the small skills \"xp-backlog\", \"xp-contract\" and \"xp-wave\" and its agents, which were of xp "+earlierBuild) {
		t.Errorf("xp list projects: error output %q, want the copy of the skill updated", stderr)
	}
	assertTheSkillIsAlsoAt(t, installed, copied)
	for _, ending := range smallSkills {
		assertTheSkillIsAlsoAt(t, installed+ending, copied+ending)
	}
	if _, stderr, _ := runXP(t, t.TempDir(), "list", "projects"); strings.Contains(stderr, "Updated") {
		t.Errorf("the next command again says %q, want nothing", stderr)
	}

	mustWrite(t, filepath.Join(copied, ".installed-by-xp"), "0.10.0 (commit 0a0a0a0, built 2026-12-25T00:00:00Z)\n")
	before := snapshot(t, home)
	if _, stderr, _ := runXP(t, t.TempDir(), "list", "projects"); strings.Contains(stderr, "skill") {
		t.Errorf("with a copy of a later release, the next command says %q, want nothing about the skill", stderr)
	}
	assertUnchanged(t, before, snapshot(t, home))
}

func TestOnWindowsTheNextCommandReplacesTheLinkThatAnEarlierBuildMadeAndSaysSo(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	asTheNextRelease(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	t.Cleanup(system.Pretend(false))
	mustInstall(t, "setup", "--only", "skill")
	t.Cleanup(system.Pretend(true))

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	if want := "xp: Replaced the link at " + link + ", which an earlier build of xp made, with a copy of the skill \"xp\" of xp " + thisBuild + "\n"; !strings.Contains(stderr, want) {
		t.Errorf("xp list projects: error output %q, want %q", stderr, want)
	}
	assertTheSkillIsAlsoAt(t, installed, link)
}

func TestOnWindowsALinkThatXPDidNotMakeWhereTheSkillIsCopiedIsLeftAndSaidOncePerCommand(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	asTheNextRelease(t)
	link := filepath.Join(home, ".claude", "skills", "xp")
	t.Cleanup(system.Pretend(true))
	mustInstall(t, "setup", "--only", "skill")
	elsewhere := filepath.Join(home, "elsewhere")
	mustWrite(t, filepath.Join(elsewhere, "SKILL.md"), "---\nname: xp\n---\nA skill of someone else.\n")
	if err := errors.Join(os.RemoveAll(link), os.Symlink(elsewhere, link)); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)

	for range 2 {
		_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

		want := "xp: left " + link + " as it is, as xp did not make it; on Windows xp copies the skill \"xp\" there: remove it and run xp setup --only skill to have the copy\n"
		if strings.Count(stderr, want) != 1 || strings.Contains(stderr, "earlier build") {
			t.Errorf("xp list projects: error output %q, want %q once", stderr, want)
		}
	}
	assertUnchanged(t, before, snapshot(t, home))
}
