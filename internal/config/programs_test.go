package config_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func keep(t *testing.T, home string, chosen map[string]string, declined ...string) {
	t.Helper()
	if err := config.KeepPrograms(home, chosen, declined); err != nil {
		t.Fatalf("KeepPrograms() error = %v", err)
	}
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
		"no file":            {"", "[programs]\ngit = \"/new/git\"\nsh = \"/bin/sh\"\ndeclined = [\"/x/git\"]\n"},
		"no table":           {mine, mine + "\n[programs]\ngit = \"/new/git\"\nsh = \"/bin/sh\"\ndeclined = [\"/x/git\"]\n"},
		"no end of line":     {"remote = \"/b\"", "remote = \"/b\"\n\n[programs]\ngit = \"/new/git\"\nsh = \"/bin/sh\"\ndeclined = [\"/x/git\"]\n"},
		"the lines of CR LF": {"# a\r\nremote = \"/b\"\r\n", "# a\r\nremote = \"/b\"\r\n\r\n[programs]\r\ngit = \"/new/git\"\r\nsh = \"/bin/sh\"\r\ndeclined = [\"/x/git\"]\r\n"},
		"the table in the middle": {
			"[programs] # of xp\n# the good one\ngit   = '/old/git' # chosen\ndeclined = [\n  \"/y/git\", # no\n]\n\n" + mine[strings.Index(mine, "["):],
			"[programs] # of xp\nsh = \"/bin/sh\"\n# the good one\ngit   = \"/new/git\" # chosen\ndeclined = [\"/x/git\", \n  \"/y/git\", # no\n]\n\n" + mine[strings.Index(mine, "["):],
		},
		"a header at the end, and an empty list": {"[programs]", "[programs]\ngit = \"/new/git\"\nsh = \"/bin/sh\"\ndeclined = [\"/x/git\"]\n"},
		"the same words in a later table": {
			"[programs]\nps = \"/bin/ps\"\n\n[projects.\"acme/repo/sample\"]\nfolder = \"/a\"\nremote = \"\"\"\ngit = \"/old/git\"\ndeclined = [\n\"\"\"\n",
			"[programs]\ngit = \"/new/git\"\nsh = \"/bin/sh\"\ndeclined = [\"/x/git\"]\nps = \"/bin/ps\"\n\n[projects.\"acme/repo/sample\"]\nfolder = \"/a\"\nremote = \"\"\"\ngit = \"/old/git\"\ndeclined = [\n\"\"\"\n",
		},
		"already there": {
			"[programs]\ndeclined = [ ]\nsh = \"/bin/sh\"\ngit = \"/new/git\"\n",
			"[programs]\ndeclined = [\"/x/git\" ]\nsh = \"/bin/sh\"\ngit = \"/new/git\"\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			path := filepath.Join(home, ".config/xp/config.toml")
			if test.before != "" {
				writeConfig(t, filepath.Join(home, ".config"), test.before)
			}

			for range 2 {
				keep(t, home, map[string]string{"git": "/new/git", "sh": "/bin/sh"}, "/x/git")
				if got := contentOf(t, path); got != test.after {
					t.Errorf("the file is\n%q\nwant\n%q", got, test.after)
				}
			}
			choice := read(t, home).Programs
			delete(choice.Kept, "ps")
			if !maps.Equal(choice.Kept, map[string]string{"git": "/new/git", "sh": "/bin/sh"}) || !slices.Contains(choice.Declined, "/x/git") {
				t.Errorf("Read() answers %+v, want what was kept", choice)
			}
		})
	}
}

func TestAPathWithAnyCharacterIsKept(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	for _, path := range []string{`/a "b"/it's\git`, "/caf\u00e9 <x>&/git", "/tab\t/git"} {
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
		path := writeConfig(t, filepath.Join(home, ".config"), content)

		err := config.KeepPrograms(home, map[string]string{"git": "/new/git"}, nil)

		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "git = \"/new/git\"") {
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
	if err := config.KeepPrograms(home, map[string]string{"git": "/new/git"}, nil); err == nil || !strings.HasPrefix(err.Error(), path+":1: ") || contentOf(t, path) != broken {
		t.Errorf("KeepPrograms() error = %v, and the file is %q", err, contentOf(t, path))
	}

	dotfile := filepath.Join(home, "dotfiles", "xp.toml")
	err := errors.Join(os.Remove(path), os.Mkdir(filepath.Dir(dotfile), 0o700), os.WriteFile(dotfile, []byte("# mine\n"), 0o644),
		os.Symlink("../../dotfiles/xp.toml", path))
	if err != nil {
		t.Fatal(err)
	}
	keep(t, home, map[string]string{"git": "/new/git"})
	if leadsTo, err := os.Readlink(path); err != nil || leadsTo != "../../dotfiles/xp.toml" {
		t.Errorf("the link leads to %q (%v), want it as it was", leadsTo, err)
	}
	info, err := os.Stat(dotfile)
	if want := "# mine\n\n[programs]\ngit = \"/new/git\"\n"; err != nil || contentOf(t, dotfile) != want || info.Mode().Perm() != 0o644 {
		t.Errorf("the file is %q with %v (%v), want %q with its mode", contentOf(t, dotfile), info, err, want)
	}
}

func TestAFolderThatCannotBeWrittenIsToldWithWhatToWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	home := gittest.IsolateOnANewHost(t)
	folder := filepath.Dir(writeConfig(t, filepath.Join(home, ".config"), "# mine\n"))
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	err := config.KeepPrograms(home, map[string]string{"git": "/new/git"}, nil)

	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "git = \"/new/git\"") {
		t.Errorf("KeepPrograms() error = %v, want what to write by hand", err)
	}
}

func TestWhatManyConfirmAtOnceIsAllKept(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "# mine\n")
	var all sync.WaitGroup
	for n := range 20 {
		all.Go(func() {
			if err := config.KeepPrograms(home, map[string]string{"git": "/new/git"}, []string{fmt.Sprintf("/%d/git", n)}); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()

	if found := read(t, home).Programs; len(found.Declined) != 20 || found.Kept["git"] != "/new/git" {
		t.Errorf("Read() answers %+v, want what each one kept", found)
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
		t.Errorf("the folder holds %v (%v), want only the file", entries, err)
	}
}
