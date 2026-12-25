package program_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

func TestAProgramOfAnEntryThatIsADriveAloneIsOfTheCurrentFolderAndWaitsForTheConfirmation(t *testing.T) {
	folder := t.TempDir()
	t.Chdir(folder)
	path := put(t, folder)
	t.Setenv("PATH", filepath.VolumeName(folder))

	err := program.Command(t.Context(), "tool").Run()
	if !errors.Is(err, exec.ErrDot) {
		t.Errorf("Run() error = %v, want %v", err, exec.ErrDot)
	}
	checkHolds(t, err, []string{path + " " + throughAnEntry(filepath.VolumeName(folder), folder), program.Flag("tool", path)})
}

func TestAnEntryWithNoDriveOrWithNoFolderAfterItsDriveIsToldWithTheFolderThatItMeant(t *testing.T) {
	here := t.TempDir()
	t.Chdir(here)
	drive := filepath.VolumeName(here)
	tools := filepath.Join(here, "my;tools")
	if err := os.Mkdir(tools, 0o700); err != nil {
		t.Fatal(err)
	}
	path := put(t, tools)
	for name, test := range map[string]struct{ entry, shown string }{
		"with no drive":               {`"` + strings.TrimPrefix(tools, drive) + `"`, strings.TrimPrefix(tools, drive)},
		"with a drive and no slash":   {`"` + drive + `my;tools"`, drive + "my;tools"},
		"of the folder and in quotes": {`"my;tools"`, "my;tools"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", test.entry+string(os.PathListSeparator)+t.TempDir())
			if got, want := program.Find("tool").Where(), path+" "+throughAnEntry(test.shown, tools); got != want {
				t.Errorf("with the entry %s it is told as %q, want %q", test.entry, got, want)
			}
		})
	}
	t.Setenv("PATH", `"`+tools+`"`)
	if got := program.Find("tool").Where(); got != path {
		t.Errorf("with a whole path in quotes it is told as %q, want %q", got, path)
	}
}

func TestTheEntryIsToldWhateverTheExtensionsAreAndWhetherOrNotWindowsLooksInTheCurrentFolder(t *testing.T) {
	here := t.TempDir()
	t.Chdir(here)
	bin := filepath.Join(here, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{here, bin} {
		if err := os.WriteFile(filepath.Join(folder, "tool.xp"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATHEXT", ".EXE;.XP")
	check := func() {
		t.Helper()
		// Find keeps nothing of what waits, so it looks each time.
		if got, want := program.Find("tool").Where(), filepath.Join(bin, "tool.xp")+" "+throughAnEntry("bin", bin); got != want {
			t.Errorf("it is told as %q, want %q", got, want)
		}
	}
	t.Setenv("PATH", "bin")
	check()
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
	check()
}
