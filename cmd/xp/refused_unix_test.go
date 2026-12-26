//go:build unix

package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAPartOfTheSkillThatTheSystemRefusesToChangeIsNamedSayingHowToFinishTheInstall(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	for name, part := range map[string]struct{ stale, refused string }{
		"the skill": {".agents/skills/xp-backlog/left-the-skill.md", ".agents/skills/xp-backlog"},
		"an agent":  {".claude/agents/xp-writer.md", ".claude/agents/xp-writer.md"},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			mustInstall(t, "setup", "--only", "skill")
			mustWrite(t, filepath.Join(home, part.stale), earlierAgent)
			before := snapshot(t, home)
			refused := filepath.Join(home, part.refused)
			if err := os.Chmod(filepath.Dir(refused), 0o500); err != nil {
				t.Fatal(err)
			}
			writable := func() { _ = os.Chmod(filepath.Dir(refused), 0o700) }
			t.Cleanup(writable)

			_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

			writable()
			want := refused + ` could not be changed, and the system says "permission denied", so it was left as it was, and so was what of ` +
				`the skill "xp" comes after it; nothing was written before it; once it can be changed, xp setup --only skill finishes the install`
			if status != 1 || !strings.Contains(stderr, want) {
				t.Errorf("xp setup --only skill: error output %q, exit status %d; want %q and 1", stderr, status, want)
			}
			assertUnchanged(t, before, snapshot(t, home))
		})
	}
}
