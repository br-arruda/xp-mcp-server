package userhome_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

func TestTheFolderOfTheUserIsHOMEWhenItIsSet(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", t.TempDir())

	if got, err := userhome.Folder(); got != home || err != nil {
		t.Errorf("Folder() = %q, %v, want %q", got, err, home)
	}
}

func TestWithHOMENotSetTheFolderOfTheUserIsUSERPROFILEOnWindowsAndNoneElsewhere(t *testing.T) {
	profile := t.TempDir()
	unset(t, "HOME")
	t.Setenv("USERPROFILE", profile)

	got, err := userhome.Folder()

	if runtime.GOOS == "windows" && (got != profile || err != nil) {
		t.Errorf("Folder() = %q, %v, want %q", got, err, profile)
	}
	if runtime.GOOS != "windows" && (err == nil || err.Error() != "HOME is not set") {
		t.Errorf("Folder() = %q, %v, want the refusal that HOME is not set", got, err)
	}
}

func TestWithNeitherSetNoFolderOfTheUserIsGuessed(t *testing.T) {
	t.Setenv("HOME", "")
	unset(t, "USERPROFILE")

	if got, err := userhome.Folder(); err == nil || !strings.HasPrefix(err.Error(), "HOME is not set") {
		t.Errorf("Folder() = %q, %v, want the refusal that HOME is not set", got, err)
	}
}

func unset(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func TestAPathIsFromTheFolderOfTheUserWrittenFromTildeAndASlashOfTheSystem(t *testing.T) {
	home := t.TempDir()
	cases := map[string]string{
		"~": home, "~/": home, "~/records": filepath.Join(home, "records"), "~/a/../b/": filepath.Join(home, "b"),
		"~other/records": "", "records/~": "", "/~/records": "", "": "",
	}
	if runtime.GOOS == "windows" {
		cases[`~\records`] = filepath.Join(home, "records")
	} else {
		cases[`~\records`] = ""
	}
	for text, want := range cases {
		got, fromHome := userhome.Within(home, text)
		if got != want || fromHome != (want != "") {
			t.Errorf("Within(%q) = %q, %t, want %q", text, got, fromHome, want)
		}
	}
}
