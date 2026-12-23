package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/system"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
	"github.com/br-arruda/xp-mcp-server/skills"
)

const (
	skillType   = "skill"
	skillMarker = ".installed-by-xp"

	defaultSkillName = "xp"

	// The backlog skill is installed beside the skill, under its name with this ending.
	backlogSuffix = "-backlog"

	skillNameRule = "up to 56 lower-case letters, digits and hyphens, starting with a letter or a digit and not ending in " + backlogSuffix
)

// What the assistants accept as the name of a skill, which has at most 64 characters, less the ending of the
// backlog skill, whose name has to be one too.
var skillName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,55}$`)

// installGoesAwayIn is the release that removes xp install skill, which xp setup --only skill replaced.
const installGoesAwayIn = "0.10.0"

func install(args []string, stdout io.Writer) error {
	if len(args) > 0 && slices.Contains(helpFlags, args[0]) {
		return flag.ErrHelp
	}
	if len(args) == 0 || args[0] != skillType {
		return misuse{`name what to install, as in "install skill"`}
	}
	flags := flag.NewFlagSet("install skill", flag.ContinueOnError)
	name := skillNameFlag(flags)
	flags.StringVar(name, "name", defaultSkillName, "the name of the skill")
	goingAwayFlag(flags, "name", "--skill-name", installGoesAwayIn)
	if err := parse(flags, args[1:]); err != nil {
		return err
	}
	if err := checkSkillName(*name); err != nil {
		return err
	}
	var told core.Setup
	err := installSkill(*name, &told)
	return errors.Join(writeSetup(stdout, told, err == nil), err)
}

func skillNameFlag(flags *flag.FlagSet) *string {
	return flags.String("skill-name", defaultSkillName, "the name of the skill and of its folder in both places, which its agents start with: "+skillNameRule)
}

func checkSkillName(name string) error {
	// A name ending as a backlog skill would take the place of the backlog skill of another.
	if !skillName.MatchString(name) || strings.HasSuffix(name, backlogSuffix) {
		return invalidValue{fmt.Sprintf("--skill-name %q is not the name of a skill: %s", name, skillNameRule)}
	}
	return nil
}

// installSkill installs or updates the skill named name, its agents and its backlog skill, and tells in told what it did and what was
// already as this build installs it.
func installSkill(name string, told *core.Setup) error {
	home, err := userhome.Folder()
	if err != nil {
		return err
	}
	// Refused before the folder of the skills is made, so that a refusal writes nothing; it is checked again once
	// the folder is held.
	if err := refuseWhatXPDidNotInstallOf(home, name); err != nil {
		return err
	}
	if err := os.MkdirAll(skillsFolder(home), 0o755); err != nil {
		return err
	}
	held, err := lockSkills(home, lock.Take)
	if err != nil {
		return err
	}
	defer func() { _ = held.Close() }()
	return installSkillHeld(home, name, told)
}

func skillsFolder(home string) string { return filepath.Join(home, ".agents", "skills") }

// skillPlaces are where the skill named name goes and where it is linked from.
func skillPlaces(home, name string) (installed, link string) {
	return filepath.Join(skillsFolder(home), name), filepath.Join(home, ".claude", "skills", name)
}

// refuseWhatXPDidNotInstallOf checks the places of the skill named name and of its backlog skill.
func refuseWhatXPDidNotInstallOf(home, name string) error {
	for _, skill := range []string{name, name + backlogSuffix} {
		if err := refuseWhatXPDidNotInstall(skillPlaces(home, skill)); err != nil {
			return err
		}
	}
	return nil
}

// errSkillsHeld says that another run holds the folder of the skills.
var errSkillsHeld = errors.New("another xp is installing a skill")

// lockSkills holds the folder of the skills, so that one run at a time replaces a skill: each starts by removing
// the folders a replacement leaves behind. The system frees the lock when the run ends, killed or not. With
// lock.Try as take it answers errSkillsHeld at once when another run holds it.
func lockSkills(home string, take func(*os.File, lock.Mode) error) (*os.File, error) {
	folder, err := lock.OpenFolder(skillsFolder(home))
	if err != nil {
		return nil, err
	}
	err = take(folder, lock.Alone)
	if errors.Is(err, lock.ErrHeld) {
		err = errSkillsHeld
	}
	if err != nil {
		return nil, errors.Join(err, folder.Close())
	}
	return folder, nil
}

// installSkillHeld is installSkill for a run that holds the folder of the skills.
func installSkillHeld(home, name string, told *core.Setup) error {
	if err := refuseWhatXPDidNotInstallOf(home, name); err != nil {
		return err
	}
	done := len(told.Done)
	err := installSkillParts(home, name, told)
	written := writtenBefore(told.Done[done:])
	if left, isLeft := errors.AsType[leftBeside](err); isLeft {
		cause, when, _ := inuse.Stopped(left.err)
		return stoppedMidway{fmt.Sprintf("%s, so it stays beside the skill that took its place, and what of the skill %q comes "+
			"after it was left as it was; %s; %s, %s takes it away and finishes the install", cause, name, written, when, updateCommand(name))}
	}
	cause, when, stopped := inuse.Stopped(err)
	if held, isHeld := errors.AsType[notPlaced](err); isHeld && stopped {
		return stoppedMidway{fmt.Sprintf("%s, so the new copy that xp wrote there could not %s, and what of the skill %q comes after it "+
			"was left as it was; %s; %s, %s finishes the install", cause, held.outcome(), name, written, when, updateCommand(name))}
	}
	if stopped {
		return stoppedMidway{fmt.Sprintf("%s, so it was left as it was, and so was what of the skill %q comes after it; %s; "+
			"%s, %s finishes the install", cause, name, written, when, updateCommand(name))}
	}
	return err
}

// writtenBefore says what an install wrote before a file that it could not change stopped it, since that stays.
func writtenBefore(done []string) string {
	if len(done) == 0 {
		return "nothing was written before it"
	}
	lines := make([]string, len(done))
	for n, line := range done {
		lines[n] = strings.ToLower(line[:1]) + line[1:]
	}
	return "before it, xp " + strings.Join(lines, ", ")
}

// leftBeside is a skill that took the place of its copy of before, which could not be taken away.
type leftBeside struct {
	replaced string
	err      error
}

func (l leftBeside) Error() string { return l.err.Error() }

func (l leftBeside) Unwrap() error { return l.err }

// notPlaced is a new copy of a skill that could not be put at installed, with what came of putting back the one of
// before, which was taken to replaced.
type notPlaced struct {
	installed, replaced string
	putBack, err        error
}

func (n notPlaced) Error() string { return n.err.Error() }

func (n notPlaced) Unwrap() error { return n.err }

func (n notPlaced) outcome() string {
	switch {
	case n.putBack == nil:
		return fmt.Sprintf("take the place of %s, which is back as it was", n.installed)
	case errors.Is(n.putBack, fs.ErrNotExist):
		return "be put in " + n.installed
	default:
		return fmt.Sprintf("be put in %s, which is missing now, as the copy of before could not be put back from %s either", n.installed, n.replaced)
	}
}

// stoppedMidway is a failure after which some of the skill, its backlog skill and its agents were written.
type stoppedMidway struct{ message string }

func (s stoppedMidway) Error() string { return s.message }

func installSkillParts(home, name string, told *core.Setup) error {
	installed, _ := skillPlaces(home, name)
	// The agents and the backlog skill go first: the skill of before does not depend on them, and its version is
	// what tells that the next build has to install all of them again, so a failure leaves it whole.
	if err := installAgents(home, name, installed, updateCommand(name), told); err != nil {
		return err
	}
	if err := placeSkill(home, name+backlogSuffix, func(written string) error { return writeBacklogSkill(written, name) }, told); err != nil {
		return err
	}
	return placeSkill(home, name, func(written string) error { return writeSkill(written, name) }, told)
}

// placeSkill puts in its place, with write, the skill folder named name and its link, and tells in told what it did.
func placeSkill(home, name string, write func(written string) error, told *core.Setup) error {
	installed, link := skillPlaces(home, name)
	if err := putSkill(installed, name, write, told); err != nil {
		return err
	}
	if system.Windows() {
		// Windows makes a link only for an administrator or in its Developer Mode, so the assistant gets a copy, which
		// takes the place of a link that xp made there before as of a folder.
		return putSkill(link, name, write, told)
	}
	linked, err := linkSkill(installed, link)
	switch {
	case err != nil:
		return err
	case linked:
		told.Done = append(told.Done, "Linked the skill from "+link)
	default:
		told.InPlace = append(told.InPlace, "the link to the skill from "+link)
	}
	return nil
}

// putSkill writes the skill folder named name at place, and tells in told what it did.
func putSkill(place, name string, write func(written string) error, told *core.Setup) error {
	done, err := replaceSkill(place, name, write)
	if _, isLeft := errors.AsType[leftBeside](err); err != nil && !isLeft {
		return err
	}
	if skill := fmt.Sprintf("the skill %q of xp %s in %s", name, buildDescription(), place); done == unchanged {
		told.InPlace = append(told.InPlace, skill)
	} else {
		told.Done = append(told.Done, done+" "+skill)
	}
	return err
}

func isLinkTo(link, target string) bool {
	found, err := os.Readlink(link)
	return err == nil && found == target
}

// updateCommand is the command that installs the skill named name again.
func updateCommand(name string) string {
	update := startedAs + " setup --only skill"
	if name != defaultSkillName {
		update += " --skill-name " + name
	}
	return update
}

// Both places are checked before anything is written, so that a refusal leaves nothing half done.
func refuseWhatXPDidNotInstall(installed, link string) error {
	if err := refuseAFolderXPDidNotInstall(installed); err != nil {
		return err
	}
	if _, err := os.Lstat(link); err != nil || isLinkTo(link, installed) {
		return nil
	}
	if system.Windows() {
		return refuseAFolderXPDidNotInstall(link)
	}
	return notInstalledByXP(link)
}

func refuseAFolderXPDidNotInstall(folder string) error {
	if info, err := os.Lstat(folder); err == nil {
		marker, err := os.Lstat(filepath.Join(folder, skillMarker))
		if !info.IsDir() || err != nil || !marker.Mode().IsRegular() {
			return notInstalledByXP(folder)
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
	return fmt.Errorf("%s is %s that xp did not install, so the skill and its agents were not written; "+
		"--skill-name <name> installs the skill under another name", path, what)
}

// The skill is written whole beside the destination and only then takes its place, so that a failure
// half way leaves the earlier install as it was. The folders beside it start with a dot, which no
// skill name does, so they are this command's own and a leftover of an interrupted run is removed.
// It answers "Installed", "Updated" or unchanged.
func replaceSkill(installed, name string, write func(written string) error) (string, error) {
	written := filepath.Join(filepath.Dir(installed), "."+name+".installing-by-xp")
	replaced := filepath.Join(filepath.Dir(installed), "."+name+".replaced-by-xp")
	if err := errors.Join(inuse.RemoveAll(written), inuse.RemoveAll(replaced)); err != nil {
		return "", err
	}
	err := write(written)
	if err == nil {
		err = markSkill(written)
	}
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(written))
	}
	earlier, err := filesIn(installed)
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(written))
	}
	now, err := filesIn(written)
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(written))
	}
	if maps.Equal(earlier, now) {
		return unchanged, inuse.RemoveAll(written)
	}
	if err := inuse.Move(installed, replaced, nil); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", errors.Join(err, os.RemoveAll(written))
	}
	if err := inuse.Move(written, installed, nil); err != nil {
		putBack := inuse.Move(replaced, installed, nil)
		return "", errors.Join(notPlaced{installed: installed, replaced: replaced, putBack: putBack, err: err}, os.RemoveAll(written))
	}
	done := "Updated"
	if earlier == nil {
		done = "Installed"
	}
	err = inuse.RemoveAll(replaced)
	if _, _, stopped := inuse.Stopped(err); stopped {
		// The next run takes it away before anything else, so the install is not undone for it.
		return done, leftBeside{replaced: replaced, err: err}
	}
	return done, err
}

// filesIn answers the content of each file under folder by its path there, or nothing when there is no folder.
func filesIn(folder string) (map[string]string, error) {
	info, err := os.Lstat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	// A link that xp made holds no file of its own, and is replaced as a folder is.
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return map[string]string{}, nil
	}
	files := map[string]string{}
	err = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		relative, _ := filepath.Rel(folder, path)
		files[relative] = string(content)
		return err
	})
	return files, err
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
		"`xp setup --only skill` updates this skill", "`"+updateCommand(name)+"` updates this skill",
	).Replace(string(skill))
	return os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte(adapted), 0o644)
}

// markSkill marks the skill folder installed as one xp installed, by this build.
func markSkill(installed string) error {
	return os.WriteFile(filepath.Join(installed, skillMarker), []byte(buildDescription()+"\n"), 0o644)
}

// writeBacklogSkill writes the backlog skill of the skill named skill, named after it and pointing to the
// references of the skill beside it. Its server it names as this program was started, which is the name that
// setup tells the person to register it under, whatever the name of the skill.
func writeBacklogSkill(installed, skill string) error {
	carried, err := fs.ReadFile(skills.Backlog, "xp-backlog/SKILL.md")
	if err != nil {
		return err
	}
	adapted := strings.NewReplacer(
		"---\nname: xp-backlog\n", "---\nname: "+skill+backlogSuffix+"\n",
		"the MCP server `xp`", "the MCP server `"+startedAs+"`",
		"](../xp/", "](../"+skill+"/",
	).Replace(string(carried))
	if err := os.MkdirAll(installed, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte(adapted), 0o644)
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

// linkSkill answers whether it made the link, which is not there when it is already right.
func linkSkill(installed, link string) (bool, error) {
	if isLinkTo(link, installed) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return false, err
	}
	return true, os.Symlink(installed, link)
}
