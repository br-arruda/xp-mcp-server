package program_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func use(t *testing.T, choice program.Choice) {
	t.Helper()
	program.Use(choice)
	t.Cleanup(func() { program.Use(program.Choice{}) })
}

func TestTheConfirmedPathIsComparedWithWhatThePATHFinds(t *testing.T) {
	kept, other := put(t, t.TempDir()), put(t, t.TempDir())
	gone := filepath.Join(t.TempDir(), "tool")
	linked := t.TempDir()
	if err := os.Symlink(kept, filepath.Join(linked, "tool")); err != nil {
		t.Fatal(err)
	}
	change := func(path string) string { return "with: xp edit settings " + program.Flag("tool", path) }
	for name, test := range map[string]struct {
		kept, path string
		declined   []string
		// The path that runs, or else why none does.
		runs          string
		refusal, says []string
	}{
		"the same":                             {kept: kept, path: filepath.Dir(kept), runs: kept},
		"the same by a link":                   {kept: kept, path: linked, runs: kept},
		"the PATH finds nothing":               {kept: kept, path: t.TempDir(), runs: kept},
		"another":                              {kept: kept, path: filepath.Dir(other), runs: kept, says: []string{other, kept, change(other), change(kept)}},
		"another that was declined":            {kept: kept, path: filepath.Dir(other), declined: []string{other}, runs: kept},
		"the kept one is gone":                 {kept: gone, path: filepath.Dir(other), refusal: []string{gone, "gone", other, change(other)}},
		"gone and the other one was declined":  {kept: gone, path: filepath.Dir(other), declined: []string{other}, refusal: []string{gone, change(other)}},
		"the kept one is gone, with no other":  {kept: gone, path: t.TempDir(), refusal: []string{"tool", gone, "finds no other", "with the yes of the person"}},
		"nothing was confirmed and it is here": {path: filepath.Dir(other), runs: other},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", test.path)
			choice := program.Choice{Declined: test.declined}
			if test.kept != "" {
				choice.Kept = map[string]string{"tool": test.kept}
			}
			use(t, choice)

			if test.runs != "" {
				checkRuns(t, test.runs)
			} else {
				err := program.Command(t.Context(), "tool").Run()
				checkHolds(t, err, test.refusal)
			}
			notices := program.Notices()
			if len(notices) != min(len(test.says), 1) {
				t.Fatalf("Notices() = %q, want one only when there is something to ask", notices)
			}
			if len(notices) == 1 {
				checkHolds(t, errors.New(notices[0]), test.says)
			}
		})
	}
}

func checkHolds(t *testing.T, err error, parts []string) {
	t.Helper()
	for _, part := range parts {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("said %v, want %q in it", err, part)
		}
	}
}

func TestAProgramOfARelativeEntryRunsOnceItIsConfirmed(t *testing.T) {
	folder := t.TempDir()
	t.Chdir(folder)
	path := put(t, folder)
	t.Setenv("PATH", ".")

	err := program.Command(t.Context(), "tool").Run()
	if !errors.Is(err, exec.ErrDot) {
		t.Errorf("Run() error = %v, want %v", err, exec.ErrDot)
	}
	checkHolds(t, err, []string{path, program.Flag("tool", path)})

	use(t, program.Choice{Kept: map[string]string{"tool": path}})
	checkRuns(t, path)
}

// throughAnEntry is what is told of a program that came from an entry of the PATH that is not a whole path.
func throughAnEntry(entry, folder string) string {
	named := `the entry "` + entry + `" of the PATH`
	if entry == "" {
		named = `an empty entry of the PATH, a ":" with nothing before or after it`
	}
	return "(through " + named + ", which is not a whole path: here it means " + folder + ", and in another folder it may find another program)"
}

func TestAnEntryThatIsNotAWholePathIsToldWithTheFolderThatItMeant(t *testing.T) {
	kept, gone := put(t, t.TempDir()), filepath.Join(t.TempDir(), "tool")
	for _, entry := range []string{".", "bin", "./bin/", "~/bin", ""} {
		if entry == "" && runtime.GOOS == "windows" {
			// It names no folder there, so nothing comes through it.
			continue
		}
		t.Run(entry, func(t *testing.T) {
			here := t.TempDir()
			t.Chdir(here)
			folder := filepath.Join(here, entry)
			if err := os.MkdirAll(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			path := put(t, folder)
			t.Setenv("PATH", entry+string(os.PathListSeparator)+t.TempDir())
			want := []string{path + " " + throughAnEntry(entry, folder), program.Flag("tool", path)}

			use(t, program.Choice{})
			checkHolds(t, program.Find("tool").Err(), want)
			use(t, program.Choice{Kept: map[string]string{"tool": gone}})
			checkHolds(t, program.Find("tool").Err(), want)
			use(t, program.Choice{Kept: map[string]string{"tool": kept}})
			program.Find("tool")
			checkHolds(t, errors.New(strings.Join(program.Notices(), "\n")), want)

			for name, answered := range map[string]program.Choice{
				"confirmed": {Kept: map[string]string{"tool": path}},
				"declined":  {Kept: map[string]string{"tool": kept}, Declined: []string{path}},
			} {
				use(t, answered)
				if found := program.Find("tool"); found.State != program.InUse || len(program.Notices()) > 0 {
					t.Errorf("once it is %s, Find() = %+v and Notices() = %q, want nothing to ask", name, found, program.Notices())
				}
			}
		})
	}
}

func TestOfAnEntryThatIsAWholePathNothingIsAdded(t *testing.T) {
	folder := t.TempDir()
	t.Chdir(folder)
	path := put(t, folder)
	t.Setenv("PATH", folder+string(os.PathListSeparator)+".")

	if found := program.Find("tool"); found.Where() != path || found.Through != "" || found.Err() != nil {
		t.Errorf("Find() = %+v, %v, told as %q; want only %s", found, found.Err(), found.Where(), path)
	}
}

func TestAPathIsValidWhereverItIsIfItCanBeExecuted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	path := standin.Put(t, filepath.Join(home, "git")).Path()
	if err := os.WriteFile(filepath.Join(home, "text"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(path)
	for _, given := range []string{path, name, "./" + name, "~/" + name} {
		if full, err := program.Full("git", given); full != path || err != nil {
			t.Errorf("Full(%q) = %q, %v, want %q", given, full, err, path)
		}
	}
	refusals := map[string]string{"": "empty", "none": "no such file", "text": "permission denied", home: "directory"}
	if runtime.GOOS == "windows" {
		// Windows says the same of a path that is missing, of a file with no extension of a program and of a folder.
		refusals = map[string]string{"": "empty", "none": "executable file not found", "text": "executable file not found", home: "executable file not found"}
	}
	for given, want := range refusals {
		if full, err := program.Full("git", given); err == nil || full != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("Full(%q) = %q, %v, want a refusal with %q", given, full, err, want)
		}
	}
	uses := "git, ps, pre-commit"
	if system.Windows() {
		// xp asks for no ps there.
		uses = "git, pre-commit"
	}
	if _, err := program.Full("make", path); err == nil || !strings.Contains(err.Error(), uses) {
		t.Errorf("Full() of another program: %v, want the ones that xp uses", err)
	}
}

func TestTheCommandThatConfirmsIsWrittenForAShell(t *testing.T) {
	for onWindows, paths := range map[bool]map[string]string{
		false: {
			"/usr/bin/git":       "--program git=/usr/bin/git",
			"/my tools/it's/git": `--program 'git=/my tools/it'\''s/git'`,
		},
		true: {
			`C:\Users\ANA~1\git.exe`:        `--program git=C:\Users\ANA~1\git.exe`,
			`C:\Program Files\it's\git.exe`: `--program "git=C:\Program Files\it's\git.exe"`,
			`C:\Users\ana\$tools\git.exe`:   `--program 'git=C:\Users\ana\$tools\git.exe'`,
		},
	} {
		t.Cleanup(system.Pretend(onWindows))
		for path, want := range paths {
			if got := program.Flag("git", path); got != want {
				t.Errorf("on Windows %t, Flag(%q) = %q, want %q", onWindows, path, got, want)
			}
		}
	}
}

func TestOnWindowsXPAsksForNoPs(t *testing.T) {
	ps := put(t, t.TempDir())
	for onWindows, want := range map[bool]string{true: "git, pre-commit", false: "git, ps, pre-commit"} {
		t.Cleanup(system.Pretend(onWindows))
		if got := strings.Join(program.Names(), ", "); got != want {
			t.Errorf("on Windows %v, the programs that xp calls are %s, want %s", onWindows, got, want)
		}
		if _, err := program.Full("ps", ps); (err != nil) != onWindows {
			t.Errorf("on Windows %v, Full(ps) error = %v", onWindows, err)
		}
	}
}
