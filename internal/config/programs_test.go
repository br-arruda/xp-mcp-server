package config_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func keep(t *testing.T, home string, chosen map[string]string, declined ...string) {
	t.Helper()
	if err := config.KeepPrograms(home, chosen, declined); err != nil {
		t.Fatalf("KeepPrograms() error = %v", err)
	}
}

// byXP has the paths that xp writes in content as it writes them on this system, and the others as onThisSystem.
func byXP(content string, paths ...string) string {
	for n, path := range paths {
		content = strings.ReplaceAll(content, strconv.Quote(path), fmt.Sprintf("\x00%d\x00", n))
	}
	content = onThisSystem(content)
	for n, path := range paths {
		content = strings.ReplaceAll(content, fmt.Sprintf("\x00%d\x00", n), strconv.Quote(gittest.Whole(path)))
	}
	return content
}

func contentOf(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestWhatIsConfirmedIsKeptInATableOfItsOwnAndTheRestStaysAsItWasWritten(t *testing.T) {
	const mine = "# mine\nremote = \"/b\" # there\n\n[projects.\"acme/repo/sample\"]\nfolder = '/a'\n"
	for name, test := range map[string]struct{ before, after string }{
		"no file":            {"", "[programs]\ngit = \"/new/git\"\npre-commit = \"/bin/pre-commit\"\ndeclined = [\"/x/git\"]\n"},
		"no table":           {mine, mine + "\n[programs]\ngit = \"/new/git\"\npre-commit = \"/bin/pre-commit\"\ndeclined = [\"/x/git\"]\n"},
		"no end of line":     {"remote = \"/b\"", "remote = \"/b\"\n\n[programs]\ngit = \"/new/git\"\npre-commit = \"/bin/pre-commit\"\ndeclined = [\"/x/git\"]\n"},
		"the lines of CR LF": {"# a\r\nremote = \"/b\"\r\n", "# a\r\nremote = \"/b\"\r\n\r\n[programs]\r\ngit = \"/new/git\"\r\npre-commit = \"/bin/pre-commit\"\r\ndeclined = [\"/x/git\"]\r\n"},
		"the table in the middle": {
			"[programs] # of xp\n# the good one\ngit   = '/old/git' # chosen\ndeclined = [\n  \"/y/git\", # no\n]\n\n" + mine[strings.Index(mine, "["):],
			"[programs] # of xp\npre-commit = \"/bin/pre-commit\"\n# the good one\ngit   = \"/new/git\" # chosen\ndeclined = [\"/x/git\", \n  \"/y/git\", # no\n]\n\n" + mine[strings.Index(mine, "["):],
		},
		"a header at the end, and an empty list": {"[programs]", "[programs]\ngit = \"/new/git\"\npre-commit = \"/bin/pre-commit\"\ndeclined = [\"/x/git\"]\n"},
		"the same words in a later table": {
			"[programs]\nps = \"/bin/ps\"\n\n[projects.\"acme/repo/sample\"]\nfolder = \"/a\"\nremote = \"\"\"\ngit = \"/old/git\"\ndeclined = [\n\"\"\"\n",
			"[programs]\ngit = \"/new/git\"\npre-commit = \"/bin/pre-commit\"\ndeclined = [\"/x/git\"]\nps = \"/bin/ps\"\n\n[projects.\"acme/repo/sample\"]\nfolder = \"/a\"\nremote = \"\"\"\ngit = \"/old/git\"\ndeclined = [\n\"\"\"\n",
		},
		"a shell that an older xp confirmed": {
			"[programs]\nsh = \"/bin/sh\"\n",
			"[programs]\ngit = \"/new/git\"\npre-commit = \"/bin/pre-commit\"\ndeclined = [\"/x/git\"]\nsh = \"/bin/sh\"\n",
		},
		"already there": {
			"[programs]\ndeclined = [ ]\npre-commit = \"/bin/pre-commit\"\ngit = \"/new/git\"\n",
			"[programs]\ndeclined = [\"/x/git\" ]\npre-commit = \"/bin/pre-commit\"\ngit = \"/new/git\"\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			path := filepath.Join(home, ".config/xp/config.toml")
			if test.before != "" {
				// What is already there is as xp wrote it.
				writeConfig(t, filepath.Join(home, ".config"), byXP(test.before, "/new/git", "/bin/pre-commit", "/x/git"))
			}

			for range 2 {
				keep(t, home, map[string]string{"git": gittest.Whole("/new/git"), "pre-commit": gittest.Whole("/bin/pre-commit")}, gittest.Whole("/x/git"))
				if got, want := contentOf(t, path), byXP(test.after, "/new/git", "/bin/pre-commit", "/x/git"); got != want {
					t.Errorf("the file is\n%q\nwant\n%q", got, want)
				}
			}
			choice := read(t, home).Programs
			delete(choice.Kept, "ps")
			if !maps.Equal(choice.Kept, map[string]string{"git": gittest.Whole("/new/git"), "pre-commit": gittest.Whole("/bin/pre-commit")}) || !slices.Contains(choice.Declined, gittest.Whole("/x/git")) {
				t.Errorf("Read() answers %+v, want what was kept", choice)
			}
		})
	}
}

func TestAPathWithAnyCharacterIsKept(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	for _, path := range []string{gittest.Whole(`/a "b"/it's\git`), gittest.Whole("/caf\u00e9 <x>&/git"), gittest.Whole("/tab\t/git")} {
		keep(t, home, map[string]string{"git": path})
		if got := read(t, home).Programs.Kept["git"]; got != path {
			t.Errorf("kept %q, want %q", got, path)
		}
	}
}

func TestWhatThePersonWroteInAnotherWayIsNotGuessed(t *testing.T) {
	for _, content := range []string{
		"programs = { git = \"/old/git\" }\n", "programs.git = \"/old/git\"\n", "[programs]\n\"git\" = \"/old/git\"\n",
		"remote = \"\"\"\n[programs]\n/b\"\"\"\n",
	} {
		home := gittest.IsolateOnANewHost(t)
		content = onThisSystem(content)
		path := writeConfig(t, filepath.Join(home, ".config"), content)

		err := config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, nil)

		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), byXP(`git = "/new/git"`, "/new/git")) {
			t.Errorf("KeepPrograms() over %q error = %v, want what to write by hand", content, err)
		}
		if got := contentOf(t, path); got != content {
			t.Errorf("the file is %q, want it as it was, %q", got, content)
		}
	}
}

func TestABrokenFileIsNotWrittenAndALinkStaysALink(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	const broken = "folder = 1\n"
	path := writeConfig(t, filepath.Join(home, ".config"), broken)
	if err := config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, nil); err == nil || !strings.HasPrefix(err.Error(), path+":1: ") || contentOf(t, path) != broken {
		t.Errorf("KeepPrograms() error = %v, and the file is %q", err, contentOf(t, path))
	}

	dotfile := filepath.Join(home, "dotfiles", "xp.toml")
	err := errors.Join(os.Remove(path), os.Mkdir(filepath.Dir(dotfile), 0o700), os.WriteFile(dotfile, []byte("# mine\n"), 0o644),
		os.Symlink("../../dotfiles/xp.toml", path))
	if err != nil {
		t.Fatal(err)
	}
	keep(t, home, map[string]string{"git": gittest.Whole("/new/git")})
	// Windows keeps where a link leads with \.
	if leadsTo, err := os.Readlink(path); err != nil || filepath.ToSlash(leadsTo) != "../../dotfiles/xp.toml" {
		t.Errorf("the link leads to %q (%v), want it as it was", leadsTo, err)
	}
	info, err := os.Stat(dotfile)
	// Windows keeps no mode but whether a file can be written.
	if want := byXP("# mine\n\n[programs]\ngit = \"/new/git\"\n", "/new/git"); err != nil || contentOf(t, dotfile) != want || !system.Windows() && info.Mode().Perm() != 0o644 {
		t.Errorf("the file is %q with %v (%v), want %q with its mode", contentOf(t, dotfile), info, err, want)
	}
}

func TestAFolderThatCannotBeWrittenIsToldWithWhatToWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	if system.Windows() {
		t.Skip("Windows keeps no mode that refuses a write in a folder; only a list of access, of the system, does")
	}
	home := gittest.IsolateOnANewHost(t)
	folder := filepath.Dir(writeConfig(t, filepath.Join(home, ".config"), "# mine\n"))
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	err := config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, nil)

	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), byXP(`git = "/new/git"`, "/new/git")) {
		t.Errorf("KeepPrograms() error = %v, want what to write by hand", err)
	}
}

func TestWhatManyConfirmAtOnceIsAllKept(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "# mine\n")
	var all sync.WaitGroup
	for n := range 20 {
		all.Go(func() {
			if err := config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, []string{gittest.Whole(fmt.Sprintf("/%d/git", n))}); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()

	if found := read(t, home).Programs; len(found.Declined) != 20 || found.Kept["git"] != gittest.Whole("/new/git") {
		t.Errorf("Read() answers %+v, want what each one kept", found)
	}
	// What a replace writes beside the file is gone; the lock of the folder is not counted, a file on Windows.
	if beside, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".config.toml-*")); err != nil || len(beside) != 0 {
		t.Errorf("beside the file there are %v (%v), want nothing", beside, err)
	}
}

func TestAFolderWhoseLockCannotBeOpenedIsToldWithWhatToWrite(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "# mine\n")
	config.LockThatCannotBeOpened(t)

	err := config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, nil)

	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), byXP(`git = "/new/git"`, "/new/git")) || contentOf(t, path) != "# mine\n" {
		t.Errorf("KeepPrograms() error = %v, and the file is %q; want what to write by hand, and no change", err, contentOf(t, path))
	}
}
