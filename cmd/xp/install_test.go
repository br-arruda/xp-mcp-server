package main_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/system"
	"github.com/br-arruda/xp-mcp-server/skills"
	"github.com/pelletier/go-toml/v2"
)

func TestSetupOfTheSkillWritesTheSkillToTheAgentsFolderLinksItFromClaudesAndSaysWhereAndFromWhichBuild(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := agentLines(home, "xp", "Installed") + smallSkillLines(home, "xp", "Installed") + skillLines(home, "xp", "Installed")
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp setup --only skill: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	assertTheSkillIsInstalled(t, installed, "xp")
	assertTheSmallSkillsAreInstalled(t, home, "xp", "xp")
	assertTheSkillIsAlsoAt(t, installed, link)
}

// skillLines is what setup says of the skill folder named name and of its link, when it did verb to both, or when
// both were already there.
func skillLines(home, name, verb string) string {
	installed, link := filepath.Join(home, ".agents", "skills", name), filepath.Join(home, ".claude", "skills", name)
	if system.Windows() {
		return fmt.Sprintf("%[1]s the skill %[2]q of xp development build in %[3]s\n%[1]s the skill %[2]q of xp development build in %[4]s\n", verb, name, installed, link)
	}
	if verb == "Already there:" {
		return fmt.Sprintf("Already there: the skill %q of xp development build in %s\nAlready there: the link to the skill from %s\n", name, installed, link)
	}
	return fmt.Sprintf("%s the skill %q of xp development build in %s\nLinked the skill from %s\n", verb, name, installed, link)
}

// smallSkills are the endings of the names of the skills that go beside the skill.
var smallSkills = []string{"-backlog", "-contract", "-wave"}

// smallSkillLines is skillLines of each small skill beside the skill named skill.
func smallSkillLines(home, skill, verb string) string {
	var lines string
	for _, ending := range smallSkills {
		lines += skillLines(home, skill+ending, verb)
	}
	return lines
}

// foldersOfTheSkill are the folders that an install of the skill named skill leaves among the skills.
func foldersOfTheSkill(skill string) []string {
	folders := []string{skill}
	for _, ending := range smallSkills {
		folders = append(folders, skill+ending)
	}
	return folders
}

// assertTheSmallSkillsAreInstalled checks that each small skill of the skill named skill is installed beside it,
// linked, named after it, and naming its references and the server, which is registered as program.
func assertTheSmallSkillsAreInstalled(t *testing.T, home, program, skill string) {
	t.Helper()
	for _, ending := range smallSkills {
		name := skill + ending
		installed, link := filepath.Join(home, ".agents", "skills", name), filepath.Join(home, ".claude", "skills", name)
		want := smallSkillOf(t, program, skill, ending)
		if got, err := os.ReadFile(filepath.Join(installed, "SKILL.md")); err != nil || string(got) != want {
			t.Errorf("the installed %s/SKILL.md (%v) is\n%s\nwant\n%s", name, err, got, want)
		}
		if marker, err := os.ReadFile(filepath.Join(installed, ".installed-by-xp")); err != nil || !strings.Contains(string(marker), "development build") {
			t.Errorf("the marker of the installed %s holds %q (%v), want the description of the build", name, marker, err)
		}
		if policy, err := fs.ReadFile(skills.Small, "xp"+ending+"/agents/openai.yaml"); err == nil {
			if got, err := os.ReadFile(filepath.Join(installed, "agents", "openai.yaml")); err != nil || !bytes.Equal(got, policy) {
				t.Errorf("the installed %s/agents/openai.yaml (%v) is\n%s\nwant\n%s", name, err, got, policy)
			}
		} else if ending == "-wave" {
			t.Errorf("the binary carries no agents/openai.yaml for xp%s: %v", ending, err)
		}
		assertTheSkillIsAlsoAt(t, installed, link)
	}
}

// assertTheSkillIsAlsoAt checks that the assistant that reads its skills at link finds there the skill installed: a
// link to it, or on Windows a copy of it, with no file shared between both.
func assertTheSkillIsAlsoAt(t *testing.T, installed, link string) {
	t.Helper()
	if !system.Windows() {
		if target, err := os.Readlink(link); err != nil || target != installed {
			t.Errorf("%s links to %q (%v), want %s", link, target, err, installed)
		}
		return
	}
	if info, err := os.Lstat(link); err != nil || !info.IsDir() {
		t.Fatalf("%s is %v (%v), want a folder", link, info, err)
	}
	copied, original := filesUnder(t, link), filesUnder(t, installed)
	if !maps.Equal(copied, original) {
		t.Errorf("%s holds %q, want what %s holds, %q", link, slices.Sorted(maps.Keys(copied)), installed, slices.Sorted(maps.Keys(original)))
	}
	for file := range original {
		one, err := os.Lstat(filepath.Join(installed, file))
		other, otherErr := os.Lstat(filepath.Join(link, file))
		if err == nil && one.IsDir() {
			continue
		}
		if err != nil || otherErr != nil || !one.Mode().IsRegular() || !other.Mode().IsRegular() || os.SameFile(one, other) {
			t.Errorf("%s in %s and in %s are %v and %v (%v, %v), want two files of their own", file, installed, link, one, other, err, otherErr)
		}
	}
}

// filesUnder answers the content of each file under folder by its path there.
func filesUnder(t *testing.T, folder string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for path, content := range snapshot(t, folder) {
		relative, err := filepath.Rel(folder, path)
		if err != nil {
			t.Fatal(err)
		}
		files[relative] = content
	}
	return files
}

func smallSkillOf(t *testing.T, program, skill, ending string) string {
	t.Helper()
	carried, err := fs.ReadFile(skills.Small, "xp"+ending+"/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer("\nname: xp"+ending+"\n", "\nname: "+skill+ending+"\n", "the MCP server `xp`", "the MCP server `"+program+"`",
		"](../xp/", "](../"+skill+"/").Replace(string(carried))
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
			want = bytes.Replace(want, []byte("Version of this skill: none, as xp did not install it."), []byte("Version of this skill: development build."), 1)
			if name != "xp" {
				want = bytes.Replace(want, []byte("`xp setup --only skill` updates"), []byte("`xp setup --only skill --skill-name "+name+"` updates"), 1)
			}
		}
		if name != "xp" && strings.HasSuffix(path, ".md") {
			want = bytes.ReplaceAll(want, []byte("`xp-writer`"), []byte("`"+name+"-writer`"))
			want = bytes.ReplaceAll(want, []byte("`xp-reviewer`"), []byte("`"+name+"-reviewer`"))
			want = bytes.ReplaceAll(want, []byte("`xp-contract`"), []byte("`"+name+"-contract`"))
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

func TestSetupOfTheSkillAgainReplacesWhatAnEarlierBuildInstalledSoThatFilesThatLeftTheSkillLeaveTheFolder(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	if _, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill"); status != 0 {
		t.Fatalf("the first install failed: %s", stderr)
	}
	left := filepath.Join(installed, "references", "left-the-skill.md")
	if err := os.WriteFile(left, []byte("a reference an earlier build carried\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installed, ".installed-by-xp"), []byte("0.1.0 (commit 0a0a0a0, built 2026-12-01T00:00:00Z)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := "Updated the skill \"xp\" of xp development build in " + installed + "\n" + agentLines(home, "xp", "Already there:") +
		smallSkillLines(home, "xp", "Already there:") + alsoAt(link, "Already there:")
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp setup --only skill again: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if _, err := os.Lstat(left); !os.IsNotExist(err) {
		t.Errorf("%s is still there after the reinstall (%v)", left, err)
	}
	assertTheSkillIsInstalled(t, installed, "xp")
	assertTheSkillIsAlsoAt(t, installed, link)
}

// alsoAt is what setup says of the place where the assistant reads the skill, when it did verb to it.
func alsoAt(link, verb string) string {
	if system.Windows() {
		return verb + " the skill \"xp\" of xp development build in " + link + "\n"
	}
	return "Already there: the link to the skill from " + link + "\n"
}

func TestOnWindowsSetupCopiesTheSkillIntoBothFoldersAndAnUpdateReplacesBoth(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installed, copied := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	// What a build that linked the skill left there is replaced too.
	t.Cleanup(system.Pretend(false))
	mustInstall(t, "setup", "--only", "skill", "--skill-name", "xp")
	for _, ending := range smallSkills {
		if err := os.Remove(filepath.Join(home, ".claude", "skills", "xp"+ending)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(system.Pretend(true))

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	want := "Installed the skill \"xp-backlog\" of xp development build in " + copied + "-backlog\n" +
		"Installed the skill \"xp-contract\" of xp development build in " + copied + "-contract\n" +
		"Installed the skill \"xp-wave\" of xp development build in " + copied + "-wave\n" +
		"Updated the skill \"xp\" of xp development build in " + copied + "\n" + agentLines(home, "xp", "Already there:") +
		"Already there: the skill \"xp-backlog\" of xp development build in " + installed + "-backlog\n" +
		"Already there: the skill \"xp-contract\" of xp development build in " + installed + "-contract\n" +
		"Already there: the skill \"xp-wave\" of xp development build in " + installed + "-wave\n" +
		"Already there: the skill \"xp\" of xp development build in " + installed + "\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp setup --only skill: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	assertTheSkillIsInstalled(t, copied, "xp")
	assertTheSkillIsAlsoAt(t, installed, copied)
	assertTheSmallSkillsAreInstalled(t, home, "xp", "xp")

	for _, place := range []string{installed, copied} {
		mustWrite(t, filepath.Join(place, "references", "left-the-skill.md"), "a reference an earlier build carried\n")
		mustWrite(t, filepath.Join(place, ".installed-by-xp"), "0.1.0 (commit 0a0a0a0, built 2026-12-01T00:00:00Z)\n")
	}

	stdout, stderr, status = runXP(t, t.TempDir(), "setup", "--only", "skill")

	want = "Updated the skill \"xp\" of xp development build in " + installed + "\nUpdated the skill \"xp\" of xp development build in " + copied + "\n"
	if !strings.HasPrefix(stdout, want) || stderr != "" || status != 0 {
		t.Errorf("xp setup --only skill again: printed %q, error output %q, exit status %d; want it to start with %q, nothing and 0", stdout, stderr, status, want)
	}
	assertTheSkillIsInstalled(t, copied, "xp")
	assertTheSkillIsAlsoAt(t, installed, copied)
}

func TestOnWindowsAFolderThatXPDidNotInstallWhereTheSkillIsCopiedIsRefused(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Cleanup(system.Pretend(true))
	copied := filepath.Join(home, ".claude", "skills", "xp")
	mustWrite(t, filepath.Join(copied, "SKILL.md"), "---\nname: xp\n---\nAn older skill.\n")
	before := snapshot(t, home)

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if says := copied + " is a folder that xp did not install"; stdout != "" || status != 1 || !strings.Contains(stderr, says) {
		t.Errorf("xp setup --only skill: printed %q, error output %q, exit status %d; want nothing, an error saying %q, and 1", stdout, stderr, status, says)
	}
	assertUnchanged(t, before, snapshot(t, home))
}

func TestSetupOfTheSkillRefusesWhatXPDidNotInstallWritingNothingAndSaysWhatIsThereAndHowToUseAnotherName(t *testing.T) {
	for _, foreign := range []struct {
		name  string
		place func(t *testing.T, installed, link string)
		says  string
	}{
		{"a skill folder without the marker", func(t *testing.T, installed, _ string) {
			mustWrite(t, filepath.Join(installed, "SKILL.md"), "---\nname: xp\n---\nAn older skill.\n")
		}, "%[1]s is a folder that xp did not install"},
		{"a link to another folder", func(t *testing.T, _, link string) {
			elsewhere := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(link))), "elsewhere")
			mustWrite(t, filepath.Join(elsewhere, "SKILL.md"), "---\nname: xp\n---\nAn older skill.\n")
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(elsewhere, link); err != nil {
				t.Fatal(err)
			}
		}, "%[2]s is a link to " + "%[3]s that xp did not install"},
		{"a regular file at the path of the link", func(t *testing.T, _, link string) {
			mustWrite(t, link, "not a skill\n")
		}, "%[2]s is a file that xp did not install"},
		{"a link at the destination to a folder xp installed", func(t *testing.T, installed, _ string) {
			mustInstall(t, "setup", "--only", "skill")
			elsewhere := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(installed))), "elsewhere")
			if err := os.Rename(installed, elsewhere); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(elsewhere, installed); err != nil {
				t.Fatal(err)
			}
		}, "%[1]s is a link to " + "%[3]s that xp did not install"},
		{"a folder of the backlog skill without the marker", func(t *testing.T, installed, _ string) {
			mustWrite(t, filepath.Join(installed+"-backlog", "SKILL.md"), "---\nname: xp-backlog\n---\nAnother skill.\n")
		}, "%[1]s-backlog is a folder that xp did not install"},
		{"a regular file at the path of the link of the backlog skill", func(t *testing.T, _, link string) {
			mustWrite(t, link+"-backlog", "not a skill\n")
		}, "%[2]s-backlog is a file that xp did not install"},
		{"a folder of the contract skill without the marker", func(t *testing.T, installed, _ string) {
			mustWrite(t, filepath.Join(installed+"-contract", "SKILL.md"), "---\nname: xp-contract\n---\nAnother skill.\n")
		}, "%[1]s-contract is a folder that xp did not install"},
		{"a folder of the wave skill without the marker", func(t *testing.T, installed, _ string) {
			mustWrite(t, filepath.Join(installed+"-wave", "SKILL.md"), "---\nname: xp-wave\n---\nAnother skill.\n")
		}, "%[1]s-wave is a folder that xp did not install"},
		{"a link at the destination to another skill xp installed", func(t *testing.T, installed, _ string) {
			mustInstall(t, "setup", "--only", "skill", "--skill-name", "other")
			if err := os.Symlink(filepath.Join(filepath.Dir(installed), "other"), installed); err != nil {
				t.Fatal(err)
			}
		}, "%[1]s is a link to " + "%[4]s that xp did not install"},
	} {
		t.Run(foreign.name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
			foreign.place(t, installed, link)
			before := snapshot(t, home)

			stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

			says := fmt.Sprintf(foreign.says, installed, link, filepath.Join(home, "elsewhere"), filepath.Join(home, ".agents", "skills", "other"))
			if stdout != "" || status != 1 || !strings.Contains(stderr, says) || !strings.Contains(stderr, "--skill-name <name>") {
				t.Errorf("xp setup --only skill: printed %q, error output %q, exit status %d; want nothing, an error saying %q and --skill-name <name>, and 1",
					stdout, stderr, status, says)
			}
			assertUnchanged(t, before, snapshot(t, home))
		})
	}
}

func assertUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for path := range maps.Collect(func(yield func(string, string) bool) {
		maps.All(before)(yield)
		maps.All(after)(yield)
	}) {
		if before[path] != after[path] {
			t.Errorf("%s changed: it was %.40q, it is %.40q", path, before[path], after[path])
		}
	}
}

func mustInstall(t *testing.T, args ...string) {
	t.Helper()
	if _, stderr, status := runXP(t, t.TempDir(), args...); status != 0 {
		t.Fatalf("xp %s failed: %s", strings.Join(args, " "), stderr)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	entries := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			entries[path] = "link to " + target
			return err
		case entry.IsDir():
			entries[path] = "folder"
			return nil
		}
		content, err := os.ReadFile(path)
		entries[path] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestSetupOfTheSkillWithANameInstallsItUnderThatNameInBothPlacesAndInItsFrontMatter(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp-dev"), filepath.Join(home, ".claude", "skills", "xp-dev")

	mustInstall(t, "setup", "--only", "skill", "--skill-name", "0-"+strings.Repeat("x", 53))
	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill", "--skill-name", "xp-dev")

	want := agentLines(home, "xp-dev", "Installed") + smallSkillLines(home, "xp-dev", "Installed") + skillLines(home, "xp-dev", "Installed")
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp setup --only skill --skill-name xp-dev: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if skill, err := os.ReadFile(filepath.Join(installed, "SKILL.md")); err != nil || !strings.HasPrefix(string(skill), "---\nname: xp-dev\n") {
		t.Errorf("the installed SKILL.md starts %.30q (%v), want the name xp-dev in its front matter", skill, err)
	}
	assertTheSkillIsInstalled(t, installed, "xp-dev")
	assertTheSmallSkillsAreInstalled(t, home, "xp", "xp-dev")
	assertTheSkillIsAlsoAt(t, installed, link)
}

func TestTheInstalledSkillSaysTheCommandThatUpdatesItWithTheNameOfTheProgramAndOfTheSkill(t *testing.T) {
	for _, install := range []struct {
		program, skill, command string
	}{
		{"xp", "xp", "xp setup --only skill"},
		{"xp", "records", "xp setup --only skill --skill-name records"},
		{"xp-dev", "xp-dev", "xp-dev setup --only skill --skill-name xp-dev"},
	} {
		home := gittest.IsolateOnANewHost(t)
		if status := xp.Run(install.program, []string{"setup", "--only", "skill", "--skill-name", install.skill}, io.Discard, io.Discard); status != 0 {
			t.Fatalf("%s setup --only skill --skill-name %s: exit status %d", install.program, install.skill, status)
		}

		skill, err := os.ReadFile(filepath.Join(home, ".agents", "skills", install.skill, "SKILL.md"))
		want := "tell the user: `" + install.command + "` updates this skill, which the next command of xp also does by itself, and restarting the assistant updates the server."
		if err != nil || !strings.Contains(string(skill), want) {
			t.Errorf("the skill %s installed by %s (%v) does not say %q:\n%.1200s", install.skill, install.program, err, want, skill)
		}
	}
}

func TestTheSmallSkillsNameTheServerAsTheProgramWasStartedWhateverTheNameOfTheSkill(t *testing.T) {
	for _, install := range []struct{ program, skill string }{{"xp", "records"}, {"xp-dev", "xp-dev"}, {"xp-dev", "xp"}} {
		home := gittest.IsolateOnANewHost(t)

		if status := xp.Run(install.program, []string{"setup", "--only", "skill", "--skill-name", install.skill}, io.Discard, io.Discard); status != 0 {
			t.Fatalf("%s setup --only skill --skill-name %s: exit status %d", install.program, install.skill, status)
		}

		assertTheSmallSkillsAreInstalled(t, home, install.program, install.skill)
	}
}

func TestSetupOfTheSkillWithANameAnAssistantWouldNotAcceptAsASkillNameIsAWrongUseThatWritesNothing(t *testing.T) {
	for _, name := range []string{"", ".", "..", "skills/xp", "../xp", "/xp", "x p", "x\ndescription: y", "a: b", "#x", "[x]",
		"Xp", "-xp", "x_p", ".xp", strings.Repeat("x", 56), "xp-backlog", "records-backlog", "records-contract", "records-wave"} {
		home := gittest.IsolateOnANewHost(t)

		stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill", "--skill-name", name)

		if stdout != "" || status != 2 || !strings.Contains(stderr, "up to 55 lower-case letters, digits and hyphens") || !strings.Contains(stderr, "-backlog, -contract or -wave") {
			t.Errorf("xp setup --only skill --skill-name %q: printed %q, error output %q, exit status %d; want nothing, a wrong use and 2",
				name, stdout, stderr, status)
		}
		if written := snapshot(t, home); len(written) != 1 {
			t.Errorf("xp setup --only skill --skill-name %q wrote %v", name, written)
		}
	}
}

func TestInstallIsRefusedAsAnyWordThatXPDoesNotKnowAndWritesNothing(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	for _, args := range [][]string{{"install"}, {"install", "skill"}, {"install", "skill", "--name", "records"}, {"install", "skill", "--help"}} {
		stdout, stderr, status := runXP(t, t.TempDir(), args...)

		if stdout != "" || status != 2 || !strings.HasPrefix(stderr, "xp: unknown command \"install\"\nusage: xp ") {
			t.Errorf("xp %s: printed %q, error output %q, exit status %d; want nothing, an unknown command with the usage and 2",
				strings.Join(args, " "), stdout, stderr, status)
		}
	}
	if written := snapshot(t, home); len(written) != 1 {
		t.Errorf("xp install wrote %v", written)
	}
}

func TestTheHelpOfSetupSaysWhereItInstallsTheSkillAndExplainsTheFlags(t *testing.T) {
	gittest.IsolateOnANewHost(t)

	stdout, _, status := runXP(t, t.TempDir(), "setup", "--help")
	if !strings.HasPrefix(stdout, "usage: xp setup [flags]\n") || !strings.Contains(stdout, "-skill-name") || !strings.Contains(stdout, "-only") ||
		!strings.Contains(stdout, ".agents/skills") || status != 0 {
		t.Errorf("xp setup --help printed %q with exit status %d; want its usage, where it installs the skill, the flags --only and --skill-name and 0", stdout, status)
	}
	for onWindows, says := range map[bool][]string{
		false: {"linked from ~/.claude/skills/<name>", "asks about its hooks on this machine"},
		true:  {"copied into ~/.claude/skills/<name>", "asks about its hooks on this machine"},
	} {
		t.Cleanup(system.Pretend(onWindows))
		stdout, _, _ := runXP(t, t.TempDir(), "setup", "--help")
		for _, said := range says {
			if !strings.Contains(strings.Join(strings.Fields(stdout), " "), said) {
				t.Errorf("on Windows %t, xp setup --help printed %q, want %q in it", onWindows, stdout, said)
			}
		}
	}
}

func TestAnInstallThatFailsHalfWayLeavesTheEarlierInstallWholeAndTheNextRunSucceeds(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installed := filepath.Join(home, ".agents", "skills", "xp")
	mustInstall(t, "setup", "--only", "skill")
	before := snapshot(t, home)
	saved := *xp.CopySkill
	t.Cleanup(func() { *xp.CopySkill = saved })
	*xp.CopySkill = func(dir string, skill fs.FS) error {
		return errors.Join(saved(dir, skill), errors.New("no space left on device"))
	}

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if stdout != agentLines(home, "xp", "Already there:")+smallSkillLines(home, "xp", "Already there:") || status != 1 || !strings.Contains(stderr, "no space left on device") {
		t.Errorf("xp setup --only skill failing half way: printed %q, error output %q, exit status %d; want only the agents, the failure and 1", stdout, stderr, status)
	}
	assertUnchanged(t, before, snapshot(t, home))
	*xp.CopySkill = saved
	mustInstall(t, "setup", "--only", "skill")
	assertTheSkillIsInstalled(t, installed, "xp")
}

func TestOnWindowsACopyThatFailsHalfWayLeavesTheLinkOfAnEarlierBuildAndTheNextRunReplacesIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	installed, link := filepath.Join(home, ".agents", "skills", "xp"), filepath.Join(home, ".claude", "skills", "xp")
	t.Cleanup(system.Pretend(false))
	mustInstall(t, "setup", "--only", "skill")
	t.Cleanup(system.Pretend(true))
	saved := *xp.CopySkill
	t.Cleanup(func() { *xp.CopySkill = saved })
	calls := 0
	*xp.CopySkill = func(dir string, skill fs.FS) error {
		calls++
		if calls >= 2 {
			return errors.Join(saved(dir, skill), errors.New("access is denied"))
		}
		return saved(dir, skill)
	}

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if status != 1 || !strings.Contains(stderr, "access is denied") {
		t.Errorf("xp setup --only skill failing at the copy: error output %q, exit status %d; want the failure and 1", stderr, status)
	}
	if target, err := os.Readlink(link); err != nil || target != installed {
		t.Errorf("%s links to %q (%v), want the link of before to %s", link, target, err, installed)
	}
	*xp.CopySkill = saved
	mustInstall(t, "setup", "--only", "skill")
	assertTheSkillIsAlsoAt(t, installed, link)
}

func TestWhatAnInterruptedInstallLeftBesideTheDestinationDoesNotStopTheNextRun(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	skillsFolder := filepath.Join(home, ".agents", "skills")
	mustWrite(t, filepath.Join(skillsFolder, ".xp.installing-by-xp", "SKILL.md"), "half of a skill\n")
	mustWrite(t, filepath.Join(skillsFolder, ".xp.replaced-by-xp", "SKILL.md"), "an earlier install\n")

	mustInstall(t, "setup", "--only", "skill")

	assertTheSkillIsInstalled(t, filepath.Join(skillsFolder, "xp"), "xp")
	if folders := foldersIn(t, skillsFolder); !slices.Equal(folders, foldersOfTheSkill("xp")) {
		t.Errorf("%s holds the folders %v, want only the installed skill and its small skills", skillsFolder, folders)
	}
}

// foldersIn answers the names of the folders in folder: what a person and an assistant see there. On Windows the
// folder also holds the file of its lock.
func foldersIn(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var folders []string
	for _, entry := range entries {
		if entry.IsDir() {
			folders = append(folders, entry.Name())
		}
	}
	return folders
}

// agentLines is what an install says of the agents of the skill named skill, each with the verb
// that says what happened to its file.
func agentLines(home, skill, verb string) string {
	var lines string
	for _, role := range []string{"writer", "reviewer"} {
		lines += fmt.Sprintf("%s the agent %s-%s for Claude Code in %s\n", verb, skill, role, filepath.Join(home, ".claude", "agents", skill+"-"+role+".md"))
		lines += fmt.Sprintf("%s the agent %s-%s for Codex in %s\n", verb, skill, role, filepath.Join(home, ".codex", "agents", skill+"-"+role+".toml"))
	}
	return lines
}

func TestSetupOfTheSkillWritesTheWriterAndTheReviewerForClaudeCodeThatPointToTheInstalledSkill(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	references := filepath.Join(home, ".agents", "skills", "xp", "references")

	mustInstall(t, "setup", "--only", "skill")

	for role, want := range map[string]struct{ reads, tools string }{
		"writer":   {"/writer.md", "Read, Edit, Write, NotebookEdit, Grep, Glob, Bash, WebFetch, WebSearch, mcp__xp__*"},
		"reviewer": {"/reviewer.md", "Read, Grep, Glob, Bash, mcp__xp__*"},
	} {
		path := filepath.Join(home, ".claude", "agents", "xp-"+role+".md")
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fields := agentFrontMatter(t, string(content))
		if fields["name"] != "xp-"+role || fields["description"] == "" || fields["tools"] != want.tools {
			t.Errorf("%s has the front matter %v, want the name xp-%s, a description and the tools %s", path, fields, role, want.tools)
		}
		if !strings.Contains(string(content), references+want.reads) || !strings.Contains(string(content), "Installed by xp development build") {
			t.Errorf("%s does not point to %s nor carry the mark of xp:\n%s", path, references+want.reads, content)
		}
	}
}

func TestTheAgentsOfClaudeCodeHaveTheServerByTheNameThatThePersonGaveIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	mustWrite(t, filepath.Join(home, ".claude.json"), `{"mcpServers": {"records": {"command": "xp", "args": ["mcp"]}, "other": {"command": "other", "args": ["mcp"]}}}`)

	mustInstall(t, "setup", "--only", "skill")

	for _, role := range []string{"writer", "reviewer"} {
		content, err := os.ReadFile(filepath.Join(home, ".claude", "agents", "xp-"+role+".md"))
		if tools := agentFrontMatter(t, string(content))["tools"]; err != nil || !strings.HasSuffix(tools, ", mcp__records__*, mcp__xp__*") {
			t.Errorf("the %s has the tools %q (%v), want those of the server records too", role, tools, err)
		}
	}
}

func agentFrontMatter(t *testing.T, content string) map[string]string {
	t.Helper()
	rest, found := strings.CutPrefix(content, "---\n")
	block, _, closed := strings.Cut(rest, "\n---\n")
	if !found || !closed {
		t.Fatalf("the agent does not open with a front matter:\n%s", content)
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(block, "\n") {
		key, value, _ := strings.Cut(line, ": ")
		fields[key] = value
	}
	return fields
}

func TestSetupOfTheSkillWritesTheWriterAndTheReviewerForCodexAndTheReviewerChangesNoFile(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	references := filepath.Join(home, ".agents", "skills", "xp", "references")

	mustInstall(t, "setup", "--only", "skill")

	for _, role := range []string{"writer", "reviewer"} {
		path := filepath.Join(home, ".codex", "agents", "xp-"+role+".toml")
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var agent struct {
			Name                  string `toml:"name"`
			Description           string `toml:"description"`
			DeveloperInstructions string `toml:"developer_instructions"`
		}
		if err := toml.Unmarshal(content, &agent); err != nil {
			t.Fatalf("%s is no TOML: %v\n%s", path, err, content)
		}
		if agent.Name != "xp-"+role || agent.Description == "" || !strings.Contains(agent.DeveloperInstructions, references+"/"+role+".md") {
			t.Errorf("%s has the name %q, the description %q and instructions that do not point to %s:\n%s",
				path, agent.Name, agent.Description, references+"/"+role+".md", agent.DeveloperInstructions)
		}
		if role == "reviewer" && !strings.Contains(agent.DeveloperInstructions, "Change no file") {
			t.Errorf("the instructions of the reviewer of Codex do not say that it changes no file:\n%s", agent.DeveloperInstructions)
		}
		if !strings.Contains(string(content), "Installed by xp development build") {
			t.Errorf("%s does not carry the mark of xp:\n%s", path, content)
		}
	}
}

func TestSetupOfTheSkillAgainSaysWhichAgentItUpdatedAndLeavesAnAgentXPDidNotWriteSayingHowToReplaceIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	mustInstall(t, "setup", "--only", "skill")
	changed := filepath.Join(home, ".claude", "agents", "xp-writer.md")
	content, err := os.ReadFile(changed)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, changed, string(content)+"A line an earlier build wrote.\n")
	foreign := filepath.Join(home, ".codex", "agents", "xp-reviewer.toml")
	mustWrite(t, foreign, "name = \"xp-reviewer\"\n")

	stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	for _, line := range []string{
		"Updated the agent xp-writer for Claude Code in " + changed + "\n",
		"Already there: the agent xp-writer for Codex in " + filepath.Join(home, ".codex", "agents", "xp-writer.toml") + "\n",
		"Left " + foreign + " as it is, as xp did not write it: remove it and run xp setup --only skill again to install the agent xp-reviewer for Codex there\n",
	} {
		if !strings.Contains(stdout, line) {
			t.Errorf("xp setup --only skill again printed %q, want the line %q", stdout, line)
		}
	}
	if stderr != "" || status != 0 {
		t.Errorf("xp setup --only skill again: error output %q, exit status %d; want nothing and 0", stderr, status)
	}
	if again, err := os.ReadFile(changed); err != nil || !bytes.Equal(again, content) {
		t.Errorf("%s was not put back as xp writes it (%v):\n%s", changed, err, again)
	}
	if kept, err := os.ReadFile(foreign); err != nil || string(kept) != "name = \"xp-reviewer\"\n" {
		t.Errorf("%s was changed (%v):\n%s", foreign, err, kept)
	}
}

func TestSetupOfTheSkillWritesTheAgentsOfCodexWhereCODEX_HOMESaysWhenItIsSet(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	codexHome := filepath.Join(t.TempDir(), "codex")
	t.Setenv("CODEX_HOME", codexHome)

	stdout, _, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	for _, role := range []string{"writer", "reviewer"} {
		path := filepath.Join(codexHome, "agents", "xp-"+role+".toml")
		if _, err := os.Stat(path); err != nil || !strings.Contains(stdout, " for Codex in "+path+"\n") || status != 0 {
			t.Errorf("the agent xp-%s of Codex is not at %s (%v), or the install did not say so:\n%s", role, path, err, stdout)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, ".codex")); !os.IsNotExist(err) {
		t.Errorf("the install wrote to %s although CODEX_HOME is set (%v)", filepath.Join(home, ".codex"), err)
	}
}

func TestAnAgentThatOnlyQuotesTheMarkOfXPLaterOnIsLeftAsItIs(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	foreign := filepath.Join(home, ".claude", "agents", "xp-writer.md")
	written := "---\nname: xp-writer\n---\nMine. Installed by xp is what xp writes at the top of its own.\n"
	mustWrite(t, foreign, written)

	stdout, _, _ := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if kept, err := os.ReadFile(foreign); err != nil || string(kept) != written || !strings.Contains(stdout, "Left "+foreign+" as it is") {
		t.Errorf("%s holds %q (%v) after the install, which printed:\n%s\nwant it left as it was", foreign, kept, err, stdout)
	}
}

func TestALinkAtThePathOfAnAgentIsNeverFollowedNorReplacedDanglingOrNot(t *testing.T) {
	for _, target := range []string{"missing.md", "marked.md"} {
		home := gittest.IsolateOnANewHost(t)
		elsewhere := filepath.Join(home, "elsewhere")
		mustWrite(t, filepath.Join(elsewhere, "marked.md"), "---\n# Installed by xp 0.1.0\nname: xp-writer\n---\n")
		link := filepath.Join(home, ".claude", "agents", "xp-writer.md")
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(elsewhere, target), link); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, elsewhere)

		stdout, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

		if !strings.Contains(stdout, "Left "+link+" as it is, as xp did not write it") || stderr != "" || status != 0 {
			t.Errorf("a link to %s: printed %q, error output %q, exit status %d; want the link left, said so, and 0", target, stdout, stderr, status)
		}
		if got, err := os.Readlink(link); err != nil || got != filepath.Join(elsewhere, target) {
			t.Errorf("the link to %s now points to %q (%v)", target, got, err)
		}
		assertUnchanged(t, before, snapshot(t, elsewhere))
	}
}

func TestAnAgentThatFailsHalfWayLeavesTheEarlierFileWholeAndNoTemporaryBesideIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	mustInstall(t, "setup", "--only", "skill")
	agents := filepath.Join(home, ".claude", "agents")
	agent := filepath.Join(agents, "xp-writer.md")
	earlier := "---\n# Installed by xp 0.1.0 (commit 0a0a0a0, built 2026-12-01T00:00:00Z)\nname: xp-writer\n---\nAn earlier build.\n"
	mustWrite(t, agent, earlier)
	saved := *xp.WriteAgentContent
	t.Cleanup(func() { *xp.WriteAgentContent = saved })
	*xp.WriteAgentContent = func(file *os.File, content []byte) error {
		return errors.Join(saved(file, content[:len(content)/2]), errors.New("no space left on device"))
	}

	_, stderr, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if status != 1 || !strings.Contains(stderr, "no space left on device") {
		t.Errorf("an agent failing half way: error output %q, exit status %d; want the failure and 1", stderr, status)
	}
	if got, err := os.ReadFile(agent); err != nil || string(got) != earlier {
		t.Errorf("%s holds %q (%v), want the earlier file whole", agent, got, err)
	}
	if entries, err := os.ReadDir(agents); err != nil || len(entries) != 2 {
		t.Errorf("%s holds %v (%v), want only the two agents of before", agents, entries, err)
	}
}

func TestAnAgentThatCannotBeWrittenLeavesTheSkillOfBefore(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	mustInstall(t, "setup", "--only", "skill")
	skill := filepath.Join(home, ".agents", "skills", "xp")
	left := filepath.Join(skill, "references", "left-the-skill.md")
	mustWrite(t, left, "a reference an earlier build carried\n")
	codexAgents := filepath.Join(home, ".codex", "agents")
	if err := os.RemoveAll(codexAgents); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, codexAgents, "a file where the folder of the agents goes\n")
	before := snapshot(t, skill)

	_, _, status := runXP(t, t.TempDir(), "setup", "--only", "skill")

	if status != 1 {
		t.Errorf("an install whose agents cannot be written ended with %d, want 1", status)
	}
	assertUnchanged(t, before, snapshot(t, skill))
}

// skillInPlace is what setup says of the skill named skill, and of its agents, when all of it is as this build installs it.
func skillInPlace(home, skill string) string {
	return agentLines(home, skill, "Already there:") +
		smallSkillLines(home, skill, "Already there:") + skillLines(home, skill, "Already there:")
}
