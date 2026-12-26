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
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}

// put puts in the folder a tool that says the path that it was called by and the PATH that it was given.
func put(t *testing.T, folder string) (path string) {
	t.Helper()
	return standin.Program(t, filepath.Join(folder, "tool"), func(call *standin.Call) standin.Then {
		call.Say(call.Program + " " + call.Getenv("PATH") + "\n")
		return standin.Exit(0)
	})
}

func checkRuns(t *testing.T, path string) {
	t.Helper()
	output, err := program.Command(t.Context(), "tool").Output()
	if want := path + " " + os.Getenv("PATH"); err != nil || strings.TrimSpace(string(output)) != want {
		t.Errorf("tool said %q (%v), want %q", output, err, want)
	}
}

func TestAProgramIsCalledByTheFullPathThatWasFoundFirst(t *testing.T) {
	earlier, later := t.TempDir(), t.TempDir()
	t.Setenv("PATH", earlier+string(os.PathListSeparator)+later)
	found := put(t, later)
	checkRuns(t, found)

	put(t, earlier)

	checkRuns(t, found)
}

func TestAProgramThatWasMissingIsFoundOnceInstalled(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", folder)
	if err := program.Command(t.Context(), "tool").Run(); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("Run() error = %v, want %v", err, exec.ErrNotFound)
	}

	checkRuns(t, put(t, folder))
}

func TestAProgramOfTheCurrentFolderIsRefused(t *testing.T) {
	for _, setting := range []string{"execerrdot=1", "execerrdot=0"} {
		for _, entry := range []string{".", "", "bin"} {
			t.Run(setting+" "+entry, func(t *testing.T) {
				t.Chdir(t.TempDir())
				if err := os.MkdirAll(filepath.Join(".", entry), 0o700); err != nil {
					t.Fatal(err)
				}
				put(t, filepath.Join(".", entry))
				t.Setenv("GODEBUG", setting)
				t.Setenv("PATH", entry+string(os.PathListSeparator)+t.TempDir())

				want := exec.ErrDot
				if entry == "" && runtime.GOOS == "windows" {
					// An empty entry names no folder there, so the PATH does not find it at all.
					want = exec.ErrNotFound
				}
				if output, err := program.Command(t.Context(), "tool").Output(); !errors.Is(err, want) || len(output) > 0 {
					t.Errorf("Output() = %q, %v, want %v", output, err, want)
				}
			})
		}
	}
}

func TestAProgramOfTheCurrentFolderThatThePATHDoesNotNameIsNotTheOneFound(t *testing.T) {
	for _, setting := range []string{"execerrdot=1", "execerrdot=0"} {
		t.Run(setting, func(t *testing.T) {
			t.Chdir(t.TempDir())
			put(t, ".")
			named := t.TempDir()
			t.Setenv("GODEBUG", setting)
			t.Setenv("PATH", named)

			if found := program.Find("tool"); found.Found != "" || !errors.Is(found.Err(), exec.ErrNotFound) {
				t.Errorf("with none in the PATH, Find() = %+v, %v; want none found", found, found.Err())
			}
			checkRuns(t, put(t, named))
		})
	}
}

func TestTheNoticesSayWhatWasAddedToThemEachTimeTheyAreAskedFor(t *testing.T) {
	t.Cleanup(program.StopNoticingAlso)
	added := []string{"first"}
	program.NoticeAlso(func() []string { return added })

	first := program.Notices()
	added = nil
	second := program.Notices()

	if len(first) != 1 || first[0] != "first" || len(second) != 0 {
		t.Errorf("the notices were %q and then %q, want [first] and then none", first, second)
	}
}

func TestAProgramOfAnEntryThatEndsInASeparatorIsFoundAtThePathThatGoGivesIt(t *testing.T) {
	folder := t.TempDir()
	path := put(t, folder)
	t.Setenv("PATH", folder+string(filepath.Separator)+string(os.PathListSeparator)+t.TempDir())

	if found := program.Find("tool"); found.Found != path || found.Err() != nil {
		t.Errorf("Find() = %+v, %v; want it found at %s", found, found.Err(), path)
	}
	checkRuns(t, path)
}

func TestAProgramNamedByItsNameAloneIsLookedForOnlyInThePATHAndOneWithAFolderWhereItSays(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, ".")
	if err := os.Mkdir("bin", 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, "bin")
	folder := t.TempDir()
	named := put(t, folder)
	for name, test := range map[string]struct {
		given, path, found string
		err                error
	}{
		"in the PATH and in the current folder": {given: "tool", path: folder, found: named},
		"only in the current folder":            {given: "tool", path: t.TempDir(), err: exec.ErrNotFound},
		"through an entry of the current one":   {given: "tool", path: "bin", err: exec.ErrDot},
		"with a folder":                         {given: "./tool", path: folder, found: standin.Named("./tool")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", test.path)
			if found, err := program.LookPath(test.given); found != test.found || !errors.Is(err, test.err) {
				t.Errorf("LookPath(%s) = %q, %v; want %q, %v", test.given, found, err, test.found, test.err)
			}
		})
	}
}
