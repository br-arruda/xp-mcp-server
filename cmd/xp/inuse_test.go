package main_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestOnWindowsASkillThatAnotherProgramKeepsOpenIsLeftWholeUntilItIsClosed(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	copied := filepath.Join(home, ".claude", "skills", "xp")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, filepath.Join(copied, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	before := snapshot(t, filepath.Dir(copied))
	release := inuse.Hold(copied, math.MaxInt)

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if status != 1 || !strings.Contains(stderr, copied+" is in use by another program, so nothing was written; try again") {
		t.Errorf("xp setup --only skill with the skill open: error output %q, exit status %d; want the skill named and 1", stderr, status)
	}
	assertUnchanged(t, before, snapshot(t, filepath.Dir(copied)))

	release()
	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")
	if want := "Updated the skill \"xp\" of xp development build in " + copied + "\n"; !strings.Contains(stdout, want) || status != 0 {
		t.Errorf("xp setup --only skill once the skill is closed: printed %q, error output %q, exit status %d; want %q and 0", stdout, stderr, status, want)
	}
	assertTheSkillIsInstalled(t, copied, "xp")
}

func TestOnWindowsAnAgentThatAnotherProgramOpensForAMomentIsUpdated(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	mustInstall(t, "setup", "--only", "skill")
	agent := filepath.Join(home, ".claude", "agents", "xp-writer.md")
	mustWrite(t, agent, "---\n# Installed by xp 0.1.0 (commit 0a0a0a0, built 2026-12-01T00:00:00Z)\nname: xp-writer\n---\nAn earlier build.\n")
	t.Cleanup(inuse.Hold(agent, 3))

	mustInstall(t, "setup", "--only", "skill")

	if got, err := os.ReadFile(agent); err != nil || strings.Contains(string(got), "An earlier build.") {
		t.Errorf("%s holds %q (%v), want the agent of this build", agent, got, err)
	}
}
