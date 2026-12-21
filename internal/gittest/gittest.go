package gittest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// IsolateFromTheUser answers the home of a host that was set up, with its git confirmed and the hooks of the records
// declined.
func IsolateFromTheUser(t *testing.T) (home string) {
	t.Helper()
	home = IsolateOnANewHost(t)
	config := filepath.Join(home, ".config", "xp", "config.toml")
	if err := errors.Join(os.MkdirAll(filepath.Dir(config), 0o700), os.WriteFile(config, []byte(Programs(t)), 0o600)); err != nil {
		t.Fatal(err)
	}
	return home
}

// IsolateOnANewHost answers the home of a host where nothing was configured.
func IsolateOnANewHost(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "xdg-data"))
	t.Setenv("XP_HOST", "laptop")
	// Codex reads its agents under CODEX_HOME when it is set, which would leave the home of the test.
	t.Setenv("CODEX_HOME", "")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	// No test leaves this host: what is not a folder or a server of the test itself is refused by git.
	t.Setenv("GIT_ALLOW_PROTOCOL", "file:http")
	// The path of git stays the same when BeforeGit changes what is there.
	if spikeHelpers() {
		// The spike looks past the helper: the home of Windows, and the git of the PATH as it is.
		t.Setenv("USERPROFILE", home)
	} else {
		folder := t.TempDir()
		if err := os.Symlink(pathOfGit(t), filepath.Join(folder, "git")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", folder+":"+os.Getenv("PATH"))
	}
	// What an earlier test of the same process read does not hold for this one.
	program.Use(program.Choice{})
	return home
}

// Programs is the end of the config.toml of IsolateFromTheUser, with the git of the test and the answer about the hooks.
func Programs(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("\n[hooks]\n\"~/.local/share/xp\" = false\n\n[programs]\ngit = %q\n", pathOfGit(t))
}

// spikeHelpers is true in the runs of the spike that skip what the helper cannot do on Windows, to see what fails after it.
func spikeHelpers() bool {
	return runtime.GOOS == "windows" && os.Getenv("XP_SPIKE_HELPERS") == "1"
}

// BuiltAs answers the name that a binary built by a test has to have to be started, in the runs of the spike that look
// past the helpers.
func BuiltAs(path string) string {
	if spikeHelpers() {
		return path + ".exe"
	}
	return path
}

func pathOfGit(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	return path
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

func WriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(pathOfGit(t), args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return string(output)
}

// BeforeGit runs a script before each git whose arguments have the words given, which the test or a process of
// it calls. It is for a test that is isolated from the user.
func BeforeGit(t *testing.T, command, script string) {
	t.Helper()
	if spikeHelpers() {
		t.Skip("spike: BeforeGit puts a sh script in the place of git")
	}
	path, git := pathOfGit(t), filepath.Join(t.TempDir(), "git")
	if err := os.Rename(path, git); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(git, path); err != nil {
			t.Error(err)
		}
	})
	wrapper := "#!/bin/sh\ncase \"$*\" in *\" " + command + " \"*)\n" + script + "\n;; esac\nexec " + git + " \"$@\"\n"
	if err := os.WriteFile(path, []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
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
