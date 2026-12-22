package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestASkillWithAFileThatAnotherProgramHoldsOpenIsUpdatedOnlyOnceItIsClosed(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	copied := filepath.Join(home, ".claude", "skills", "xp")
	mustInstall(t, "setup", "--only", "skill")
	mustWrite(t, filepath.Join(copied, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
	before := snapshot(t, filepath.Dir(copied))
	closeIt := gittest.OpenAsAnotherProgram(t, filepath.Join(copied, "SKILL.md"))

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if status != 1 || !strings.Contains(stderr, copied+" is in use by another program, so nothing was written; try again") {
		t.Errorf("xp setup --only skill with a file of the skill open: error output %q, exit status %d; want the skill named and 1", stderr, status)
	}
	assertUnchanged(t, before, snapshot(t, filepath.Dir(copied)))

	closeIt()
	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")
	if want := "Updated the skill \"xp\" of xp development build in " + copied + "\n"; !strings.Contains(stdout, want) || status != 0 {
		t.Errorf("xp setup --only skill once the file is closed: printed %q, error output %q, exit status %d; want %q and 0", stdout, stderr, status, want)
	}
}
