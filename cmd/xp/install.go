package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/skills"
)

const (
	skillType   = "skill"
	skillMarker = ".installed-by-xp"

	defaultSkillName = "xp"

	skillNameRule = "up to 64 lower-case letters, digits and hyphens, starting with a letter or a digit"
)

// What the assistants accept as the name of a skill.
var skillName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func install(args []string, stdout io.Writer) error {
	if len(args) > 0 && slices.Contains(helpFlags, args[0]) {
		return flag.ErrHelp
	}
	if len(args) == 0 || args[0] != skillType {
		return misuse{`name what to install, as in "install skill"`}
	}
	flags := flag.NewFlagSet("install skill", flag.ContinueOnError)
	name := flags.String("name", defaultSkillName, "the name of the skill and of its folder in both places: "+skillNameRule)
	err := parse(flags, args[1:])
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Writes the skill this build carries to ~/.agents/skills/<name> and links it from ~/.claude/skills/<name>, " +
			"and writes its agents <name>-writer and <name>-reviewer to ~/.claude/agents and ~/.codex/agents. " +
			"Run again, it replaces what xp installed there before; a folder, a link or an agent that xp did not write is never replaced."
		return asked
	}
	if err != nil {
		return err
	}
	if !skillName.MatchString(*name) {
		return invalidValue{fmt.Sprintf("--name %q is not the name of a skill: %s", *name, skillNameRule)}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	installed, link := filepath.Join(home, ".agents", "skills", *name), filepath.Join(home, ".claude", "skills", *name)
	if err := refuseWhatXPDidNotInstall(installed, link); err != nil {
		return err
	}
	// The agents go first: the skill of before does not depend on them, so a failure leaves it whole.
	if err := installAgents(home, *name, installed, updateCommand(*name), stdout); err != nil {
		return err
	}
	if err := replaceSkill(installed, *name); err != nil {
		return err
	}
	if err := linkSkill(installed, link); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Installed the skill %q of xp %s in %s\nLinked it from %s\n", *name, buildDescription(), installed, link)
	return err
}

// updateCommand is the command that installs the skill named name again.
func updateCommand(name string) string {
	update := startedAs + " install skill"
	if name != defaultSkillName {
		update += " --name " + name
	}
	return update
}

// Both places are checked before anything is written, so that a refusal leaves nothing half done.
func refuseWhatXPDidNotInstall(installed, link string) error {
	if info, err := os.Lstat(installed); err == nil {
		marker, err := os.Lstat(filepath.Join(installed, skillMarker))
		if !info.IsDir() || err != nil || !marker.Mode().IsRegular() {
			return notInstalledByXP(installed)
		}
	}
	if _, err := os.Lstat(link); err == nil {
		if target, err := os.Readlink(link); err != nil || target != installed {
			return notInstalledByXP(link)
		}
	}
	return nil
}

func notInstalledByXP(path string) error {
	what := "a file"
	if info, err := os.Lstat(path); err == nil && info.IsDir() {
		what = "a folder"
	}
	if target, err := os.Readlink(path); err == nil {
		what = "a link to " + target
	}
	return fmt.Errorf("%s is %s that xp did not install, so nothing was written; "+
		"--name <name> installs the skill under another name", path, what)
}

// The skill is written whole beside the destination and only then takes its place, so that a failure
// half way leaves the earlier install as it was. The folders beside it start with a dot, which no
// skill name does, so they are this command's own and a leftover of an interrupted run is removed.
func replaceSkill(installed, name string) error {
	written := filepath.Join(filepath.Dir(installed), "."+name+".installing-by-xp")
	replaced := filepath.Join(filepath.Dir(installed), "."+name+".replaced-by-xp")
	if err := errors.Join(os.RemoveAll(written), os.RemoveAll(replaced)); err != nil {
		return err
	}
	if err := writeSkill(written, name); err != nil {
		return errors.Join(err, os.RemoveAll(written))
	}
	if err := os.Rename(installed, replaced); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, os.RemoveAll(written))
	}
	if err := os.Rename(written, installed); err != nil {
		// Best effort: with no earlier install there is nothing to put back.
		_ = os.Rename(replaced, installed)
		return errors.Join(err, os.RemoveAll(written))
	}
	return os.RemoveAll(replaced)
}

var copySkill = os.CopyFS

func writeSkill(installed, name string) error {
	carried, err := fs.Sub(skills.XP, "xp")
	if err != nil {
		return err
	}
	if err := copySkill(installed, carried); err != nil {
		return err
	}
	if err := nameTheAgents(installed, name); err != nil {
		return err
	}
	skill, err := os.ReadFile(filepath.Join(installed, "SKILL.md"))
	if err != nil {
		return err
	}
	adapted := strings.NewReplacer(
		"---\nname: xp\n", "---\nname: "+name+"\n",
		"Version of this skill: none, as xp did not install it.", "Version of this skill: "+buildDescription()+".",
		"`xp install skill` updates this skill", "`"+updateCommand(name)+"` updates this skill",
	).Replace(string(skill))
	if err := os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte(adapted), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(installed, skillMarker), []byte(buildDescription()+"\n"), 0o644)
}

// nameTheAgents gives the agents the skill names the names installAgents writes them under, which start
// with the name of the skill.
func nameTheAgents(installed, name string) error {
	if name == defaultSkillName {
		return nil
	}
	named := strings.NewReplacer("`xp-writer`", "`"+name+"-writer`", "`xp-reviewer`", "`"+name+"-reviewer`")
	return filepath.WalkDir(installed, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(path, []byte(named.Replace(string(content))), 0o644)
	})
}

func linkSkill(installed, link string) error {
	if target, err := os.Readlink(link); err == nil && target == installed {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	return os.Symlink(installed, link)
}
