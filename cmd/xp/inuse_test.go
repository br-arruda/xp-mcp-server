package main_test

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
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

func TestOnWindowsANewSkillThatAnotherProgramHoldsForAMomentStillTakesItsPlace(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	installed := filepath.Join(home, ".agents", "skills", "xp-backlog")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, filepath.Join(installed, "SKILL.md"), "the skill of an earlier build\n")
	refused := 0
	t.Cleanup(inuse.HoldWhile(filepath.Join(home, ".agents", "skills", ".xp-backlog.installing-by-xp"), 4, func() { refused++ }))

	mustInstall(t, "setup", "--only", "skill")

	if refused == 0 {
		t.Error("the new folder was put in its place without going by what another program holds")
	}
	if skill, err := os.ReadFile(filepath.Join(installed, "SKILL.md")); err != nil || !strings.HasPrefix(string(skill), "---\nname: xp-backlog\n") {
		t.Errorf("the backlog skill holds %.40q (%v), want the one of this build", skill, err)
	}
	if folders := foldersIn(t, filepath.Dir(installed)); !slices.Equal(folders, foldersOfTheSkill("xp")) {
		t.Errorf("the folder of the skills holds the folders %v, want only the skill and its small skills", folders)
	}
}

func TestOnWindowsANewSkillThatStaysHeldLeavesTheOneOfBeforeInItsPlaceAndTheNextRunFinishes(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	installed := filepath.Join(home, ".agents", "skills", "xp")
	written := filepath.Join(home, ".agents", "skills", ".xp.installing-by-xp")
	replaced := filepath.Join(home, ".agents", "skills", ".xp.replaced-by-xp")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, filepath.Join(installed, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	before := snapshot(t, filepath.Dir(installed))
	release := inuse.Hold(written, math.MaxInt)
	putBack := 0
	t.Cleanup(inuse.HoldWhile(replaced, 4, func() { putBack++ }))

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := written + " is in use by another program, so the new copy that xp wrote there could not take the place of " + installed +
		", which is back as it was, and what of the skill \"xp\" comes after it was left as it was; nothing was written before it; " +
		"once it is closed, xp setup --only skill finishes the install"
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("xp setup --only skill with the new folder held: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
	if putBack == 0 {
		t.Error("the skill of before was put back without going by what another program holds")
	}
	assertUnchanged(t, before, snapshot(t, filepath.Dir(installed)))

	release()
	mustInstall(t, "setup", "--only", "skill")
	assertTheSkillIsInstalled(t, installed, "xp")
}

func TestOnWindowsASkillThatCouldNotBePutBackEitherIsSaidToBeMissingAndWhereItIs(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	installed := filepath.Join(home, ".agents", "skills", "xp")
	written := filepath.Join(home, ".agents", "skills", ".xp.installing-by-xp")
	replaced := filepath.Join(home, ".agents", "skills", ".xp.replaced-by-xp")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, filepath.Join(installed, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	releases := []func(){inuse.Hold(written, math.MaxInt), inuse.Hold(replaced, math.MaxInt)}

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := written + " is in use by another program, so the new copy that xp wrote there could not be put in " + installed +
		", which is missing now, as the copy of before could not be put back from " + replaced + " either, and what of the skill \"xp\" " +
		"comes after it was left as it was; "
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("xp setup --only skill with both folders held: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
	if _, err := os.Stat(filepath.Join(replaced, "references", "left-the-skill.md")); err != nil {
		t.Errorf("the copy of before is not whole where the message says: %v", err)
	}

	for _, release := range releases {
		release()
	}
	mustInstall(t, "setup", "--only", "skill")
	assertTheSkillIsInstalled(t, installed, "xp")
}

func TestOnWindowsAFirstInstallThatStaysHeldSaysNothingOfASkillOfBefore(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	installed := filepath.Join(home, ".agents", "skills", "xp-backlog")
	written := filepath.Join(home, ".agents", "skills", ".xp-backlog.installing-by-xp")
	t.Cleanup(inuse.Hold(written, math.MaxInt))

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := written + " is in use by another program, so the new copy that xp wrote there could not be put in " + installed +
		", and what of the skill \"xp\" comes after it was left as it was; "
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("a first xp setup --only skill with the new folder held: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestOnWindowsTheNewFolderOfASkillWithNothingToUpdateIsTakenAwayOnceItIsFree(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	mustInstall(t, "setup", "--only", "skill")
	before := snapshot(t, home)
	refused := 0
	t.Cleanup(inuse.HoldWhile(filepath.Join(home, ".agents", "skills", ".xp.installing-by-xp"), 4, func() { refused++ }))

	mustInstall(t, "setup", "--only", "skill")

	if refused == 0 {
		t.Error("the new folder was taken away without going by what another program holds")
	}
	assertUnchanged(t, before, snapshot(t, home))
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
	for _, place := range []string{copied, copied + "-backlog", copied + "-contract", copied + "-wave"} {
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
