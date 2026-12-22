package main_test

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const earlierAgent = "---\n# Installed by xp 0.1.0 (commit 0a0a0a0, built 2026-12-01T00:00:00Z)\nname: xp-writer\n---\nAn earlier build.\n"

func TestOnWindowsASkillThatAnotherProgramKeepsOpenIsLeftWholeSayingWhatWasWrittenAndTheNextRunFinishes(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	copied := filepath.Join(home, ".claude", "skills", "xp")
	agent := filepath.Join(home, ".claude", "agents", "xp-writer.md")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, agent, earlierAgent)
	mustWrite(t, filepath.Join(copied, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	before := snapshot(t, filepath.Dir(copied))
	release := inuse.Hold(copied, math.MaxInt)

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if told := "Updated the agent xp-writer for Claude Code in " + agent + "\n"; !strings.Contains(stdout, told) {
		t.Errorf("xp setup --only skill with the skill open printed %q, want it to tell %q", stdout, told)
	}
	want := copied + " is in use by another program, so it was left as it was, and so was what of the skill \"xp\" " +
		"comes after it; before it, xp updated the agent xp-writer for Claude Code in " + agent +
		"; once it is closed, xp setup --only skill finishes the install"
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("xp setup --only skill with the skill open: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
	assertUnchanged(t, before, snapshot(t, filepath.Dir(copied)))

	release()
	stdout, stderr, status = runXP(t, t.TempDir(), "setup", "--only", "skill")
	if want := "Updated the skill \"xp\" of xp development build in " + copied + "\n"; !strings.Contains(stdout, want) || status != 0 {
		t.Errorf("xp setup --only skill once the skill is closed: printed %q, error output %q, exit status %d; want %q and 0", stdout, stderr, status, want)
	}
	assertTheSkillIsInstalled(t, copied, "xp")
}

func TestOnWindowsASkillOpenBeforeAnythingWasWrittenSaysThatNothingWas(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	installed := filepath.Join(home, ".agents", "skills", "xp")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, filepath.Join(installed, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	t.Cleanup(inuse.Hold(installed, math.MaxInt))

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := installed + " is in use by another program, so it was left as it was, and so was what of the skill \"xp\" " +
		"comes after it; nothing was written before it; once it is closed, xp setup --only skill finishes the install"
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("xp setup --only skill with the skill open: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestOnWindowsTheCopyOfBeforeThatAnotherProgramKeepsOpenIsSaidAndTheNextRunTakesItAwayAndFinishes(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	installed, copied := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	mustInstall(t, "setup", "--only", "skill")
	for _, place := range []string{installed, copied} {
		mustWrite(t, filepath.Join(place, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	}
	before := snapshot(t, filepath.Dir(copied))
	replaced := filepath.Join(home, ".agents", "skills", ".xp.replaced-by-xp")
	release := inuse.Hold(replaced, math.MaxInt)

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := replaced + " is in use by another program, so it stays beside the skill that took its place, and what of the " +
		"skill \"xp\" comes after it was left as it was; before it, xp updated the skill \"xp\" of xp development build in " +
		installed + "; once it is closed, xp setup --only skill takes it away and finishes the install"
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("xp setup --only skill with the copy of before open: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
	assertTheSkillIsInstalled(t, installed, "xp")
	assertUnchanged(t, before, snapshot(t, filepath.Dir(copied)))

	release()
	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")
	if want := "Updated the skill \"xp\" of xp development build in " + copied + "\n"; !strings.Contains(stdout, want) || status != 0 {
		t.Errorf("xp setup --only skill once it is closed: printed %q, error output %q, exit status %d; want %q and 0", stdout, stderr, status, want)
	}
	if _, err := os.Lstat(replaced); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: %v, want it taken away", replaced, err)
	}
}

func TestOnWindowsALeftoverThatAnotherProgramKeepsOpenStopsTheNextRunSayingWhatItWrote(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	mustInstall(t, "setup", "--only", "skill")
	agent := filepath.Join(home, ".claude", "agents", "xp-writer.md")
	mustWrite(t, agent, earlierAgent)
	replaced := filepath.Join(home, ".agents", "skills", ".xp.replaced-by-xp")
	mustWrite(t, filepath.Join(replaced, "SKILL.md"), "the skill of before\n")
	t.Cleanup(inuse.Hold(replaced, math.MaxInt))

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := replaced + " is in use by another program, so it was left as it was, and so was what of the skill \"xp\" " +
		"comes after it; before it, xp updated the agent xp-writer for Claude Code in " + agent
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("xp setup --only skill with a leftover open: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestOnWindowsAnAgentThatAnotherProgramOpensForAMomentIsUpdated(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	mustInstall(t, "setup", "--only", "skill")
	agent := filepath.Join(home, ".claude", "agents", "xp-writer.md")
	mustWrite(t, agent, earlierAgent)
	t.Cleanup(inuse.Hold(agent, 3))

	mustInstall(t, "setup", "--only", "skill")

	if got, err := os.ReadFile(agent); err != nil || strings.Contains(string(got), "An earlier build.") {
		t.Errorf("%s holds %q (%v), want the agent of this build", agent, got, err)
	}
}

func TestOnWindowsTheUpdateOfTheNextCommandStoppedByAnOpenSkillSaysWhatItUpdatedAndTheOneAfterFinishes(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	home := gittest.IsolateOnANewHost(t)
	installedByAnEarlierBuild(t, home, "xp", earlierBuild, "xp setup --only skill")
	asTheNextRelease(t)
	copied := filepath.Join(home, ".claude", "skills", "xp")
	// The copies are of the earlier build too, as it wrote them.
	for _, place := range []string{copied, copied + "-backlog"} {
		mustWrite(t, filepath.Join(place, ".installed-by-xp"), earlierBuild+"\n")
	}
	release := inuse.Hold(copied, math.MaxInt)

	_, stderr, _ := runXP(t, t.TempDir(), "list", "projects")

	want := "xp: the skill \"xp\", which was of xp " + earlierBuild + ", was not updated to xp " + thisBuild + " whole: " +
		copied + " is in use by another program, so it was left as it was, and so was what of the skill \"xp\" comes after it; " +
		"before it, xp updated the agent xp-writer for Claude Code in " + filepath.Join(home, ".claude", "agents", "xp-writer.md")
	if !strings.Contains(stderr, want) || !strings.Contains(stderr, "; once it is closed, xp setup --only skill finishes the install\n") ||
		strings.Contains(stderr, "were not installed again") {
		t.Errorf("xp list projects with the skill open: error output %q, want it to start with %q and say how to finish", stderr, want)
	}
	assertTheAgentsAreOf(t, home, "xp", thisBuild)

	release()
	_, stderr, _ = runXP(t, t.TempDir(), "list", "projects")
	if !strings.Contains(stderr, "xp: Updated the skill \"xp\"") {
		t.Errorf("xp list projects once the skill is closed: error output %q, want the update finished", stderr)
	}
	if skill, err := os.ReadFile(filepath.Join(copied, ".installed-by-xp")); err != nil || string(skill) != thisBuild+"\n" {
		t.Errorf("the copy of the skill is of %q (%v), want %s", skill, err, thisBuild)
	}
}
