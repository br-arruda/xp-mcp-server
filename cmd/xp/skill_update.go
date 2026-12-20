package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// skillOfAnotherBuild is a skill that this program installed, as another build of it.
type skillOfAnotherBuild struct {
	name, build string
}

var (
	installedSkillVersion = regexp.MustCompile(`Version of this skill: (.+?)\. `)
	installedSkillUpdate  = regexp.MustCompile("`([^`]+)` updates this skill")
)

// skillsOfAnotherBuild answers the skills that this program installed and that another build of it wrote. A skill
// is of this program when the command that its SKILL.md says updates it is the one this program would write, with
// the name it was started by and the name of the skill, and when its build is one that follows says this build
// installs again.
func skillsOfAnotherBuild() []skillOfAnotherBuild {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	folder := filepath.Join(home, ".agents", "skills")
	// What the folder cannot tell is taken for no skill: no command may fail because of it.
	entries, _ := os.ReadDir(folder)
	var found []skillOfAnotherBuild
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		installed := filepath.Join(folder, entry.Name())
		if _, err := os.Lstat(filepath.Join(installed, skillMarker)); err != nil {
			continue
		}
		skill, err := os.ReadFile(filepath.Join(installed, "SKILL.md"))
		if err != nil {
			continue
		}
		version, update := installedSkillVersion.FindSubmatch(skill), installedSkillUpdate.FindSubmatch(skill)
		if version == nil || update == nil {
			continue
		}
		build, name := string(version[1]), entry.Name()
		if follows(build) && slices.Contains(updateCommands(name), string(update[1])) {
			found = append(found, skillOfAnotherBuild{name, build})
		}
	}
	return found
}

// updateCommands are the commands that this program writes, and wrote before xp setup took the place of
// xp install skill, to install the skill named name again.
func updateCommands(name string) []string {
	before := startedAs + " install skill"
	if name != defaultSkillName {
		before += " --name " + name
	}
	return []string{updateCommand(name), before}
}

// follows is whether a skill that build installed is to be installed again by this build: one of another build
// of the same kind, release or development. A build that does not know its commit, as a test binary or one made
// with -buildvcs=false, cannot tell another of its kind from itself, so it neither follows nor is followed.
func follows(build string) bool {
	this := buildDescription()
	return build != this && isDevelopment(build) == isDevelopment(this) && build != developmentBuild && this != developmentBuild
}

func isDevelopment(build string) bool { return strings.HasPrefix(build, developmentBuild) }

// updatesTheSkills is whether the command line args, the first run of a new build, installs again the skills
// that another build installed. The server only reads, and the version and the help are asked to know what
// a binary is, before it is used.
func updatesTheSkills(args []string) bool {
	if len(args) == 0 || args[0] == "mcp" || args[0] == versionFlag {
		return false
	}
	return !slices.ContainsFunc(args, func(arg string) bool { return slices.Contains(helpFlags, arg) })
}

// updateTheSkills installs again, as xp setup --only skill does, each skill of another build of this program,
// and says what it did with each in one line.
func updateTheSkills(name string, stderr io.Writer) error {
	var failed []error
	for _, skill := range skillsOfAnotherBuild() {
		var told core.Setup
		line := fmt.Sprintf("Updated the skill %q and its agents, which were of xp %s, to xp %s", skill.name, skill.build, buildDescription())
		if err := installSkill(skill.name, &told); err != nil {
			line = fmt.Sprintf("the skill %q and its agents are of xp %s, and were not installed again: %v", skill.name, skill.build, err)
		}
		line = strings.Join(append([]string{line}, told.Left...), "; ")
		_, err := fmt.Fprintf(stderr, "%s: %s\n", name, line)
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// skillNotices say, for a server, which skills of this program are of another build, and how to install them
// again: a server writes only the records.
func skillNotices() []string {
	var notices []string
	for _, skill := range skillsOfAnotherBuild() {
		notices = append(notices, fmt.Sprintf("the skill %q and its agents are of xp %s, not of this server, xp %s: %s installs them again",
			skill.name, skill.build, buildDescription(), updateCommand(skill.name)))
	}
	return notices
}
