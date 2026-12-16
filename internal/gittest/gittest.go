package gittest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func IsolateFromTheUser(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "xdg-data"))
	t.Setenv("XP_HOST", "laptop")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	// No test leaves this host: what is not a folder or a server of the test itself is refused by git.
	t.Setenv("GIT_ALLOW_PROTOCOL", "file:http")
	return home
}

func NewCheckout(t *testing.T, origin string) string {
	t.Helper()
	checkout := filepath.Join(t.TempDir(), "checkout")
	Git(t, "", "init", "--quiet", checkout)
	Git(t, checkout, "-c", "user.name=test", "-c", "user.email=test@example.com",
		"commit", "--quiet", "--allow-empty", "--message", "start")
	if origin != "" {
		Git(t, checkout, "remote", "add", "origin", origin)
	}
	return checkout
}

func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return string(output)
}

// BeforeGit runs a script before each git whose arguments have the words given, which the test or a process of
// it calls.
func BeforeGit(t *testing.T, command, script string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	wrapper := "#!/bin/sh\ncase \"$*\" in *\" " + command + " \"*)\n" + script + "\n;; esac\nexec " + git + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(folder, "git"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+":"+os.Getenv("PATH"))
}

// ArrivesAtTheNextCommit hides the last commits of the remote until this host commits, as when another host
// sends them after this one looked.
func ArrivesAtTheNextCommit(t *testing.T, remote string, commits int) {
	t.Helper()
	branch := strings.TrimSpace(Git(t, remote, "for-each-ref", "--format=%(refname)", "refs/heads"))
	last := strings.TrimSpace(Git(t, remote, "rev-parse", branch))
	Git(t, remote, "update-ref", branch, fmt.Sprint(last, "~", commits))
	hidden := filepath.Join(t.TempDir(), "hidden")
	if err := os.WriteFile(hidden, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	BeforeGit(t, "commit --quiet", "rm '"+hidden+"' 2>/dev/null && git --git-dir='"+remote+"' update-ref "+branch+" "+last)
}
