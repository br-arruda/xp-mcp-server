package main_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/skills"
)

func TestInstallSkillWritesTheSkillToTheAgentsFolderLinksItFromClaudesAndSaysWhereAndFromWhichBuild(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")

	stdout, stderr, status := runXP(t, t.TempDir(), "install", "skill")

	want := "Installed the skill \"xp\" of xp development build in " + installed + "\nLinked it from " + link + "\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp install skill: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	assertTheSkillIsInstalled(t, installed, "xp")
	if target, err := os.Readlink(link); err != nil || target != installed {
		t.Errorf("%s links to %q (%v), want %s", link, target, err, installed)
	}
}

func assertTheSkillIsInstalled(t *testing.T, installed, name string) {
	t.Helper()
	carried, err := fs.Sub(skills.XP, "xp")
	if err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(carried, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want, _ := fs.ReadFile(carried, path)
		if path == "SKILL.md" {
			want = bytes.Replace(want, []byte("\nname: xp\n"), []byte("\nname: "+name+"\n"), 1)
		}
		if got, err := os.ReadFile(filepath.Join(installed, path)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("the installed %s differs from the skill the binary carries (%v)", path, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if marker, err := os.ReadFile(filepath.Join(installed, ".installed-by-xp")); err != nil || !strings.Contains(string(marker), "development build") {
		t.Errorf("the marker of the installed skill holds %q (%v), want the description of the build", marker, err)
	}
}

func TestInstallSkillAgainReplacesWhatAnEarlierBuildInstalledSoThatFilesThatLeftTheSkillLeaveTheFolder(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	if _, stderr, status := runXP(t, t.TempDir(), "install", "skill"); status != 0 {
		t.Fatalf("the first install failed: %s", stderr)
	}
	left := filepath.Join(installed, "references", "left-the-skill.md")
	if err := os.WriteFile(left, []byte("a reference an earlier build carried\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installed, ".installed-by-xp"), []byte("0.1.0 (commit 0a0a0a0, built 2026-12-01T00:00:00Z)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, status := runXP(t, t.TempDir(), "install", "skill")

	want := "Installed the skill \"xp\" of xp development build in " + installed + "\nLinked it from " + link + "\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp install skill again: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if _, err := os.Lstat(left); !os.IsNotExist(err) {
		t.Errorf("%s is still there after the reinstall (%v)", left, err)
	}
	assertTheSkillIsInstalled(t, installed, "xp")
	if target, err := os.Readlink(link); err != nil || target != installed {
		t.Errorf("%s links to %q (%v), want %s", link, target, err, installed)
	}
}
