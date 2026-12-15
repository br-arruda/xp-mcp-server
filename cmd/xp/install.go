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
	if _, err := os.Stat(filepath.Join(installed, skillMarker)); err == nil {
		if err := os.RemoveAll(installed); err != nil {
			return err
		}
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
