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

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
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
	// Since 2.54 git cleans a small repository too, after a commit or a push, and goes on after its command ended: it
	// would still write in the folder of a test that is taken away. The configuration of the system is the one that no
	// test sets and that also the git of a remote reads, which before 2.47 obeys only receive.autogc after a push.
	withNoCleaning := filepath.Join(t.TempDir(), "gitconfig")
	WriteFile(t, withNoCleaning, "[maintenance]\n\tauto = false\n[receive]\n\tautogc = false\n")
	t.Setenv("GIT_CONFIG_SYSTEM", withNoCleaning)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "0")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	// No test leaves this host: what is not a folder or a server of the test itself is refused by git.
	t.Setenv("GIT_ALLOW_PROTOCOL", "file:http")
	folder := t.TempDir()
	putGit(t, folder)
	t.Setenv("PATH", folder+string(os.PathListSeparator)+withoutFoldersOfTests(os.Getenv("PATH")))
	// What an earlier test of the same process read does not hold for this one.
	program.Use(program.Choice{})
	return home
}

// UseHome makes the folder the one of the user, by each name that the system and its programs ask it by. On Windows
// HOME is not set, as in cmd and PowerShell.
func UseHome(t *testing.T, home string) {
	t.Helper()
	homes[home] = true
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

// gitOfATest is the git that IsolateOnANewHost put in the first folder of the PATH, which is not there until a play
// comes before git: on Windows nothing but a stand-in can be there, and a stand-in is one more process at each start
// of git.
type gitOfATest struct {
	// at is the path of the stand-in, and real what it stands before.
	at, real string
	// owner is the test that isolated the host, which the stand-in lasts as long as.
	owner  testing.TB
	before *standin.StandIn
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

func gitIn(folder string) *gitOfATest { return gitAt(placeOfGit(folder)) }

func placeOfGit(folder string) string { return standin.Named(filepath.Join(folder, "git")) }

// withoutFoldersOfTests leaves out of the PATH the folders of the hosts that were isolated before: a stand-in that a
// play put there would be found where the git of the machine is meant to be.
func withoutFoldersOfTests(path string) string {
	var kept []string
	for _, folder := range filepath.SplitList(path) {
		if gitIn(folder) == nil {
			kept = append(kept, folder)
		}
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// putGit keeps the folder for a stand-in of the git that the test finds now.
func putGit(t *testing.T, folder string) {
	t.Helper()
	path := placeOfGit(folder)
	mine := &gitOfATest{at: path, real: RealGit(t), owner: t}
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
// calls; "*" is every git. It is for a test that is isolated from the user. From the first play on, the git that the
// test finds and that the host confirmed is a stand-in, until the test that isolated the host ends.
func BeforeGit(t *testing.T, command string, play standin.Play) {
	t.Helper()
	if err := beforeGit(t, command, play); err != nil {
		t.Fatal(err)
	}
}

func beforeGit(t *testing.T, command string, play standin.Play) error {
	t.Helper()
	mine, err := gitOfThisTest(t)
	if err != nil {
		return err
	}
	if mine.before == nil {
		// A play of a subtest still finds the stand-in in the rest of the test, as it found the git of the host.
		mine.before = standin.Put(mine.owner, mine.at).Before(mine.real)
		if err := pointXPAt(mine.real, mine.before.Path()); err != nil {
			return err
		}
	}
	words := command
	if command == "*" {
		words = ""
	}
	t.Cleanup(mine.before.When(words, play))
	return nil
}

// gitOfThisTest answers the git of the test that the PATH comes to before any other.
func gitOfThisTest(t *testing.T) (*gitOfATest, error) {
	t.Helper()
	found := pathOfGit(t)
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		if mine := gitIn(folder); mine != nil {
			return mine, nil
		}
		if filepath.Clean(folder) == filepath.Dir(found) {
			break
		}
	}
	return nil, fmt.Errorf("the git that was found, %s, is not one that IsolateOnANewHost put in a folder of this test: nothing is put in its place", found)
}

// pointXPAt makes the host confirm the stand-in where it confirmed the git of the machine, and makes xp in this
// process look for git again, as xp does on its next command.
func pointXPAt(real, standIn string) error {
	home, err := userhome.Folder()
	if err != nil {
		return err
	}
	read, err := config.Read(home)
	if err != nil {
		return err
	}
	if kept := read.Programs.Kept["git"]; kept != "" && program.Same(kept, real) {
		if err := config.KeepPrograms(home, map[string]string{"git": standIn}, nil); err != nil {
			return err
		}
		if read, err = config.Read(home); err != nil {
			return err
		}
	}
	program.Use(read.Programs)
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

// HereAndOnWindows runs the test on this system and, where this is not Windows, again as xp serves a person there,
// so that what Windows changes fails here first.
func HereAndOnWindows(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	t.Run("here", test)
	if !system.Windows() {
		t.Run("on Windows", func(t *testing.T) {
			t.Cleanup(system.Pretend(true))
			test(t)
		})
	}
}

// GitOfItsOwn puts in the folder a git that is a file of its own and stands before the git of the machine.
func GitOfItsOwn(t *testing.T, folder string) string {
	t.Helper()
	// Once the stand-in is in the folder where the test runs, Windows finds it there before the git of the machine.
	real := RealGit(t)
	return standin.Put(t, filepath.Join(folder, "git")).Before(real).Path()
}
