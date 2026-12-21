//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type gitRun struct {
	home, dir string
}

func (g gitRun) git(env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = g.dir
	cmd.Env = append(os.Environ(), "HOME="+g.home, "USERPROFILE="+g.home, "XDG_CONFIG_HOME=", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=spike", "GIT_AUTHOR_EMAIL=spike@example.com", "GIT_COMMITTER_NAME=spike", "GIT_COMMITTER_EMAIL=spike@example.com")
	cmd.Env = append(cmd.Env, env...)
	output, err := cmd.CombinedOutput()
	return strings.Join(strings.Fields(string(output)), " "), err
}

func gitNul() {
	info, err := os.Stat(os.DevNull)
	say(4, "os.DevNull=%q os.Stat -> %s", os.DevNull, errText(err))
	if err == nil {
		again, _ := os.Stat(os.DevNull)
		say(4, "os.Stat(os.DevNull): mode=%v size=%d same-file-as-itself=%v", info.Mode(), info.Size(), os.SameFile(info, again))
	}
	home := must(os.MkdirTemp("", "home"))
	g := gitRun{home, filepath.Join(home, "repo")}
	version, _ := gitRun{home, home}.git(nil, "--version")
	say(4, "%s", version)
	must(gitRun{home, home}.git(nil, "init", "--quiet", "repo"))
	must(0, os.WriteFile(filepath.Join(g.dir, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\necho HOOK-RAN >&2\nexit 1\n"), 0o755))
	must(0, os.WriteFile(filepath.Join(g.dir, "f.txt"), []byte("one\n"), 0o644))
	must(g.git(nil, "add", "f.txt"))

	for _, null := range []string{"", os.DevNull, "/dev/null", "nul"} {
		args := []string{"commit", "--quiet", "--allow-empty", "--message", "try"}
		if null != "" {
			args = append([]string{"-c", "core.hooksPath=" + null}, args...)
		}
		output, err := g.git(nil, args...)
		say(4, "core.hooksPath=%q commit with a pre-commit hook that refuses -> %s output=%q", null, errText(err), output)
	}

	must(0, os.MkdirAll(filepath.Join(home, ".config", "git"), 0o755))
	must(0, os.WriteFile(filepath.Join(home, ".config", "git", "attributes"), []byte("* spike=global\n"), 0o644))
	must(0, os.WriteFile(filepath.Join(home, ".config", "git", "ignore"), []byte("ignored.txt\n"), 0o644))
	must(0, os.WriteFile(filepath.Join(g.dir, "ignored.txt"), []byte("x\n"), 0o644))
	for _, null := range []string{"", os.DevNull, "/dev/null"} {
		var first []string
		if null != "" {
			first = []string{"-c", "core.attributesFile=" + null}
		}
		output, err := g.git(nil, append(first, "check-attr", "spike", "--", "f.txt")...)
		say(4, "core.attributesFile=%q check-attr of an attribute of the file of the home -> %s output=%q", null, errText(err), output)
		first = nil
		if null != "" {
			first = []string{"-c", "core.excludesFile=" + null}
		}
		output, err = g.git(nil, append(first, "status", "--porcelain", "--untracked-files=all")...)
		say(4, "core.excludesFile=%q status with a file that the file of the home ignores -> %s output=%q", null, errText(err), output)
	}

	must(0, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = spike-global\n"), 0o644))
	for _, null := range []string{"", os.DevNull, "/dev/null"} {
		var env []string
		if null != "" {
			env = []string{"GIT_CONFIG_GLOBAL=" + null}
		}
		output, err := g.git(env, "config", "--get", "user.name")
		say(4, "GIT_CONFIG_GLOBAL=%q config --get of a value of the file of the home -> %s output=%q", null, errText(err), output)
		output, err = g.git(env, "config", "--global", "--list")
		say(4, "GIT_CONFIG_GLOBAL=%q config --global --list -> %s output=%q", null, errText(err), output)
		output, err = g.git(env, "config", "--list", "--show-origin")
		say(4, "GIT_CONFIG_GLOBAL=%q config --list --show-origin -> %s output=%q", null, errText(err), output)
	}
	output, err := g.git([]string{"GIT_CONFIG_GLOBAL=" + os.DevNull}, "config", "--global", "spike.written", "yes")
	say(4, "GIT_CONFIG_GLOBAL=%q config --global <write> -> %s output=%q", os.DevNull, errText(err), output)
	entries, _ := os.ReadDir(g.dir)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	say(4, "files of the repository after all of it (none may be named NUL): %v", names)
}
