package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/system"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

// skillOfAnotherBuild is a skill that this program installed, as another build of it.
type skillOfAnotherBuild struct {
	name, build string
	// On Windows, the place of the copy where an earlier build of xp made a link, or where something is that xp did
	// not make, which is left as it is.
	linked, foreign string
}

var (
	installedSkillVersion = regexp.MustCompile(`Version of this skill: (.+?)\. `)
	installedSkillUpdate  = regexp.MustCompile("`([^`]+)` updates this skill")
)

// skillsOfAnotherBuild answers the skills that this program installed and that another build of it wrote. A skill
// is of this program when the command that its SKILL.md says updates it is the one this program would write, with
// the name it was started by and the name of the skill, and when its build is one that follows says this build
// installs again.
func skillsOfAnotherBuild(home string) []skillOfAnotherBuild {
	folder := skillsFolder(home)
	// What the folder cannot tell is taken for no skill: no command may fail because of it.
	entries, _ := os.ReadDir(folder)
	var found []skillOfAnotherBuild
	for _, entry := range entries {
		// No skill of xp starts with a dot, but the folder that another run is writing does, and on Windows a file open
		// in it, also for a moment, keeps that run from putting it in its place.
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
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
		if !slices.Contains(updateCommands(name), string(update[1])) {
			continue
		}
		if follows(build) {
			found = append(found, skillOfAnotherBuild{name: name, build: build})
		} else if behind, isBehind := copyBehind(home, name, build); isBehind {
			found = append(found, behind)
		}
	}
	return found
}

// updateCommands are the commands that this program writes, and wrote until xp setup took the place of xp install skill,
// in the skill named name to say what updates it. A skill of then is still known by that command, which is gone.
func updateCommands(name string) []string {
	before := startedAs + " install skill"
	if name != defaultSkillName {
		before += " --name " + name
	}
	return []string{updateCommand(name), before}
}

// follows is whether a skill that build installed is to be installed again by this build: one of an earlier
// release, when this is a release, so that two releases in use in different folders do not take the skill back and
// forth; or of another commit, when this is a development build. A build that does not know its commit, as a test
// binary or one made with -buildvcs=false, cannot tell another of its kind from itself, so it neither follows nor
// is followed.
func follows(build string) bool {
	this := buildDescription()
	if isDevelopment(this) {
		return isDevelopment(build) && build != this && build != developmentBuild && this != developmentBuild
	}
	earlier, _, _ := strings.Cut(build, " ")
	return !isDevelopment(build) && isEarlierRelease(earlier, version)
}

// isEarlierRelease compares two versions as x.y.z with an optional -suffix, which comes before the version without
// it. What is not such a version is never earlier, so that nothing is replaced on a guess.
func isEarlierRelease(earlier, later string) bool {
	earlierNumbers, earlierSuffix, earlierOK := releaseParts(earlier)
	laterNumbers, laterSuffix, laterOK := releaseParts(later)
	if !earlierOK || !laterOK {
		return false
	}
	if order := slices.Compare(earlierNumbers, laterNumbers); order != 0 {
		return order < 0
	}
	switch {
	case earlierSuffix == laterSuffix:
		return false
	case earlierSuffix == "" || laterSuffix == "":
		return laterSuffix == ""
	}
	return earlierSuffix < laterSuffix
}

func releaseParts(release string) (numbers []int, suffix string, ok bool) {
	numbered, suffix, _ := strings.Cut(strings.TrimPrefix(release, "v"), "-")
	for part := range strings.SplitSeq(numbered, ".") {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return nil, "", false
		}
		numbers = append(numbers, number)
	}
	return numbers, suffix, len(numbers) == 3
}

func isDevelopment(build string) bool { return strings.HasPrefix(build, developmentBuild) }

// updatesTheSkills is whether the command line args, the first run of a new build, installs again the skills
// that another build installed. The server only reads, and the version and the help are asked to know what
// a binary is, before it is used.
func updatesTheSkills(args []string) bool {
	if len(args) == 0 || args[0] == "mcp" || args[0] == versionFlag || onlyTheHooks(args) || checksDecisions(args) {
		return false
	}
	return !slices.ContainsFunc(args, func(arg string) bool { return slices.Contains(helpFlags, arg) })
}

// onlyTheHooks is whether args are of xp setup --only hooks, which promises to leave the skill as it is.
func onlyTheHooks(args []string) bool {
	if args[0] != "setup" {
		return false
	}
	for i, arg := range args {
		// The parser of the flags takes one dash as it takes two.
		flag, dashed := strings.CutPrefix(arg, "-")
		flag = strings.TrimPrefix(flag, "-")
		value, given := strings.CutPrefix(flag, "only=")
		if !given && flag == "only" && i+1 < len(args) {
			value, given = args[i+1], true
		}
		if dashed && given && value == "hooks" {
			return true
		}
	}
	return false
}

// updateTheSkills installs again, as xp setup --only skill does, each skill of another build of this program,
// and says what it did with each in one line. Runs at once leave it to the one that holds the folder of the
// skills, which looks again once it holds it, for another may have just done it.
func updateTheSkills(name string, stderr io.Writer) error {
	home, err := userhome.Folder()
	if err != nil || len(skillsOfAnotherBuild(home)) == 0 {
		return nil
	}
	held, err := lockSkills(home, lock.Try)
	if err != nil {
		// A command never fails because of the skill, nor says anything while another run installs it.
		return nil
	}
	defer func() { _ = held.Close() }()
	var failed []error
	for _, skill := range skillsOfAnotherBuild(home) {
		var told core.Setup
		backlog := skill.name + backlogSuffix
		line := fmt.Sprintf("Updated the skill %q, its backlog skill %q and its agents, which were of xp %s, to xp %s",
			skill.name, backlog, skill.build, buildDescription())
		failure := fmt.Sprintf("the skill %q, its backlog skill %q and its agents are of xp %s, and were not installed again", skill.name, backlog, skill.build)
		switch {
		case skill.foreign != "":
			_, err := fmt.Fprintf(stderr, "%s: left %s as it is, as xp did not make it; on Windows xp copies the skill %q there: remove it and run %s to have the copy\n",
				name, skill.foreign, skill.name, updateCommand(skill.name))
			failed = append(failed, err)
			continue
		case skill.linked != "":
			line = fmt.Sprintf("Replaced the link at %s, which an earlier build of xp made, with a copy of the skill %q of xp %s", skill.linked, skill.name, buildDescription())
			failure = fmt.Sprintf("the link at %s, which an earlier build of xp made, was not replaced with a copy of the skill %q", skill.linked, skill.name)
		}
		err := installSkillHeld(home, skill.name, &told)
		if _, midway := errors.AsType[stoppedMidway](err); midway {
			line = fmt.Sprintf("the skill %q, which was of xp %s, was not updated to xp %s whole: %v", skill.name, skill.build, buildDescription(), err)
		} else if err != nil {
			line = fmt.Sprintf("%s: %v", failure, err)
		} else if len(told.Done) == 0 && len(told.Left) == 0 {
			continue
		}
		line = strings.Join(append([]string{line}, told.Left...), "; ")
		_, err = fmt.Fprintf(stderr, "%s: %s\n", name, line)
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// skillNotices say, for a server, which skills of this program are of another build, and how to install them
// again: a server writes only the records.
func skillNotices() []string {
	home, err := userhome.Folder()
	if err != nil {
		return nil
	}
	var notices []string
	for _, skill := range skillsOfAnotherBuild(home) {
		switch {
		case skill.foreign != "":
			continue
		case skill.linked != "":
			notices = append(notices, fmt.Sprintf("the link at %s, which an earlier build of xp made, is to be replaced with a copy of the skill %q: %s does it",
				skill.linked, skill.name, updateCommand(skill.name)))
			continue
		}
		notices = append(notices, fmt.Sprintf("the skill %q and its agents are of xp %s, not of this server, xp %s: %s installs them again",
			skill.name, skill.build, buildDescription(), updateCommand(skill.name)))
	}
	return notices
}

// copyBehind answers, on Windows, whether the copy of the skill named name, or of its backlog skill, that the
// assistant reads is not the one in the folder of the skills, as one that an earlier build left or that failed half
// way, with the build that it says it is of. Only a build that installed the skill in the folder of the skills
// replaces its copy, as follows says of that skill, so that no build takes back the copy of another; a place with
// nothing is left to xp setup.
func copyBehind(home, name, build string) (skillOfAnotherBuild, bool) {
	if !system.Windows() || build != buildDescription() || build == developmentBuild {
		return skillOfAnotherBuild{}, false
	}
	for _, skill := range []string{name, name + backlogSuffix} {
		installed, copied := skillPlaces(home, skill)
		info, err := os.Lstat(copied)
		switch {
		case err != nil:
			continue
		case isLinkTo(copied, installed):
			return skillOfAnotherBuild{name: name, linked: copied}, true
		case !info.IsDir():
			return skillOfAnotherBuild{name: name, foreign: copied}, true
		}
		// The mark and SKILL.md tell a build from another, and are all that a run with nothing to do reads.
		mark, err := os.ReadFile(filepath.Join(copied, skillMarker))
		if err != nil {
			continue
		}
		for _, file := range []string{skillMarker, "SKILL.md"} {
			original, err := os.ReadFile(filepath.Join(installed, file))
			now, errOfCopy := os.ReadFile(filepath.Join(copied, file))
			if copied := strings.TrimSpace(string(mark)); err == nil && (errOfCopy != nil || !bytes.Equal(original, now)) && follows(copied) {
				return skillOfAnotherBuild{name: name, build: copied}, true
			}
		}
	}
	return skillOfAnotherBuild{}, false
}
