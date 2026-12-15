package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/br-arruda/xp-mcp-server/skills"
)

const skillMarker = ".installed-by-xp"

func install(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("install skill", flag.ContinueOnError)
	if err := parse(flags, args[1:]); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	name := "xp"
	installed, link := filepath.Join(home, ".agents", "skills", name), filepath.Join(home, ".claude", "skills", name)
	if err := refuseWhatXPDidNotInstall(installed, link); err != nil {
		return err
	}
	if err := os.RemoveAll(installed); err != nil {
		return err
	}
	if err := writeSkill(installed); err != nil {
		return err
	}
	if err := linkSkill(installed, link); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Installed the skill %q of xp %s in %s\nLinked it from %s\n", name, buildDescription(), installed, link)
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

func writeSkill(installed string) error {
	carried, err := fs.Sub(skills.XP, "xp")
	if err != nil {
		return err
	}
	if err := os.CopyFS(installed, carried); err != nil {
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
