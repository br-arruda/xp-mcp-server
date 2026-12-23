package main_test

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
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

	if status != 1 || !strings.Contains(stderr, copied+" ") || !strings.Contains(stderr, ", so it was left as it was") {
		t.Errorf("xp setup --only skill with a file of the skill open: error output %q, exit status %d; want the skill named and 1", stderr, status)
	}
	assertUnchanged(t, before, snapshot(t, filepath.Dir(copied)))

	closeIt()
	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")
	if want := "Updated the skill \"xp\" of xp development build in " + copied + "\n"; !strings.Contains(stdout, want) || status != 0 {
		t.Errorf("xp setup --only skill once the file is closed: printed %q, error output %q, exit status %d; want %q and 0", stdout, stderr, status, want)
	}
}

func TestANewSkillWithAFileThatAnotherProgramOpensForAMomentTakesItsPlace(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	copySkill := *xp.CopySkill
	t.Cleanup(func() { *xp.CopySkill = copySkill })
	*xp.CopySkill = func(written string, carried fs.FS) error {
		if err := copySkill(written, carried); err != nil {
			return err
		}
		closeIt := gittest.OpenAsAnotherProgram(t, filepath.Join(written, "references", "code.md"))
		time.AfterFunc(time.Second, closeIt)
		return nil
	}

	mustInstall(t, "setup", "--only", "skill")

	assertTheSkillIsInstalled(t, filepath.Join(home, ".agents", "skills", "xp"), "xp")
	assertTheSkillIsInstalled(t, filepath.Join(home, ".claude", "skills", "xp"), "xp")
}
