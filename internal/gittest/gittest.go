package gittest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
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
	UseHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "xdg-data"))
	t.Setenv("XP_HOST", "laptop")
	// Codex reads its agents under CODEX_HOME when it is set, which would leave the home of the test.
	t.Setenv("CODEX_HOME", "")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	// No test leaves this host: what is not a folder or a server of the test itself is refused by git.
	t.Setenv("GIT_ALLOW_PROTOCOL", "file:http")
	folder := t.TempDir()
	putGit(t, folder)
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	// What an earlier test of the same process read does not hold for this one.
	program.Use(program.Choice{})
	return home
}

// UseHome makes the folder the one of the user, by each name that the system and its programs ask it by. On Windows
// HOME is not set, as in cmd and PowerShell.
func UseHome(t *testing.T, home string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Setenv("HOME", home)
		return
	}
	t.Setenv("HOME", "")
	if err := os.Unsetenv("HOME"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", home)
	// git looks for its home there before USERPROFILE.
	t.Setenv("HOMEDRIVE", filepath.VolumeName(home))
	t.Setenv("HOMEPATH", strings.TrimPrefix(home, filepath.VolumeName(home)))
}

// Drive is what a whole path starts with before its first slash: C: on Windows, and nothing elsewhere.
func Drive() string {
	if runtime.GOOS == "windows" {
		return "C:"
	}
	return ""
}

// Whole is the whole path of this system for one written from /.
func Whole(path string) string { return filepath.FromSlash(Drive() + path) }

// Home is the folder of the user, as xp finds it, or nothing where it is not set.
func Home() string {
	home, _ := userhome.Folder()
	return home
}

// gitOfATest is the git that IsolateOnANewHost put in a folder of a test.
type gitOfATest struct {
	real string
	// before is what stands in its place while something comes before it, and always where a link does not do.
	before *standin.StandIn
	plays  int
}

var gits = struct {
	sync.Mutex
	byPath map[string]*gitOfATest
}{byPath: map[string]*gitOfATest{}}

func gitAt(path string) *gitOfATest {
	gits.Lock()
	defer gits.Unlock()
	return gits.byPath[path]
}

// putGit gives the test a git of its own path, which stays the same when BeforeGit changes what is there.
func putGit(t *testing.T, folder string) {
	t.Helper()
	mine := &gitOfATest{real: pathOfGit(t)}
	if earlier := gitAt(mine.real); earlier != nil {
		mine.real = earlier.real
	}
	path := filepath.Join(folder, "git")
	if runtime.GOOS == "windows" {
		// A link to the git of Windows does not find the rest of its installation, and asks for a privilege.
		mine.before = standin.Put(t, path).Before(mine.real)
		path = mine.before.Path()
	} else if err := os.Symlink(mine.real, path); err != nil {
		t.Fatal(err)
	}
	gits.Lock()
	gits.byPath[path] = mine
	gits.Unlock()
	t.Cleanup(func() {
		gits.Lock()
		delete(gits.byPath, path)
		gits.Unlock()
	})
}

// Programs is the end of the config.toml of IsolateFromTheUser, with the git of the test and the answer about the hooks.
func Programs(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("\n[hooks]\n\"~/.local/share/xp\" = false\n\n[programs]\ngit = %q\n", pathOfGit(t))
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

// BeforeGit does the play before each git whose arguments have the words given, which the test or a process of it
// calls; "*" is every git. It is for a test that is isolated from the user.
func BeforeGit(t *testing.T, command string, play standin.Play) {
	t.Helper()
	if err := beforeGit(t, command, play); err != nil {
		t.Fatal(err)
	}
}

func beforeGit(t *testing.T, command string, play standin.Play) error {
	t.Helper()
	path := pathOfGit(t)
	mine := gitAt(path)
	if mine == nil {
		return fmt.Errorf("the git that was found, %s, is not one that IsolateOnANewHost put in a folder of this test: nothing is put in its place", path)
	}
	if mine.before == nil {
		if err := os.Remove(path); err != nil {
			return err
		}
		mine.before = standin.Put(t, path).Before(mine.real)
	}
	words := command
	if command == "*" {
		words = ""
	}
	forget := mine.before.When(words, play)
	mine.plays++
	t.Cleanup(func() {
		forget()
		mine.plays--
		if mine.plays > 0 || runtime.GOOS == "windows" {
			return
		}
		// The stand-in ends with the test that put it, and the git of the others is the link again.
		mine.before.Close()
		mine.before = nil
		if err := errors.Join(os.Remove(path), os.Symlink(mine.real, path)); err != nil {
			t.Error(err)
		}
	})
	return nil
}

// ArrivesAtTheNextCommit hides the last commits of the remote until this host commits, as when another host
// sends them after this one looked.
func ArrivesAtTheNextCommit(t *testing.T, remote string, commits int) {
	t.Helper()
	branch := strings.TrimSpace(Git(t, remote, "for-each-ref", "--format=%(refname)", "refs/heads"))
	last := strings.TrimSpace(Git(t, remote, "rev-parse", branch))
	Git(t, remote, "update-ref", branch, fmt.Sprint(last, "~", commits))
	git := pathOfGit(t)
	var hidden atomic.Bool
	hidden.Store(true)
	BeforeGit(t, "commit --quiet", func(*standin.Call) standin.Then {
		if hidden.Swap(false) {
			if output, err := exec.Command(git, "--git-dir="+remote, "update-ref", branch, last).CombinedOutput(); err != nil {
				t.Errorf("the commits that were hidden did not arrive: %v\n%s", err, output)
			}
		}
		return standin.GoOn
	})
}

// RealGit answers the git of the machine, which the one of the test stands before.
func RealGit(t *testing.T) string {
	t.Helper()
	path := pathOfGit(t)
	if mine := gitAt(path); mine != nil {
		return mine.real
	}
	return path
}
