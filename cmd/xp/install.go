package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/br-arruda/xp-mcp-server/skills"
)

const skillMarker = ".installed-by-xp"

func install(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("install skill", flag.ContinueOnError)
	name := flags.String("name", "xp", "the name of the skill and of its folder in both places")
	if err := parse(flags, args[1:]); err != nil {
		return err
	}
	if *name == "" || *name == "." || *name == ".." || strings.ContainsAny(*name, `/`+string(filepath.Separator)) {
		return misuse{fmt.Sprintf("--name %q is not a single folder name", *name)}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	installed, link := filepath.Join(home, ".agents", "skills", *name), filepath.Join(home, ".claude", "skills", *name)
	if err := refuseWhatXPDidNotInstall(installed, link); err != nil {
		return err
	}
	if err := os.RemoveAll(installed); err != nil {
		return err
	}
	if err := writeSkill(installed, *name); err != nil {
		return err
	}
	if err := linkSkill(installed, link); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Installed the skill %q of xp %s in %s\nLinked it from %s\n", *name, buildDescription(), installed, link)
	return err
}

// Both places are checked before anything is written, so that a refusal leaves nothing half done.
func refuseWhatXPDidNotInstall(installed, link string) error {
	if _, err := os.Lstat(installed); err == nil {
		if _, err := os.Stat(filepath.Join(installed, skillMarker)); err != nil {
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

func writeSkill(installed, name string) error {
	carried, err := fs.Sub(skills.XP, "xp")
	if err != nil {
		return err
	}
	if err := os.CopyFS(installed, carried); err != nil {
		return err
	}
	skill, err := fs.ReadFile(carried, "SKILL.md")
	if err != nil {
		return err
	}
	named := bytes.Replace(skill, []byte("---\nname: xp\n"), []byte("---\nname: "+name+"\n"), 1)
	if err := os.WriteFile(filepath.Join(installed, "SKILL.md"), named, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(installed, skillMarker), []byte(buildDescription()+"\n"), 0o644)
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
