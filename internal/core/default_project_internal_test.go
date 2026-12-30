package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTheDefaultOfAFolderIsOneWhateverTheCaseOfItsLettersWhereTheSystemTakesItForOne(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Shop")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(folder), "sHOP")
	given, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}
	inOther, err := os.Stat(other)
	isOne := err == nil && os.SameFile(given, inOther)

	if same := keyOf(folder) == keyOf(other); same != isOne {
		t.Errorf("keyOf(%q) = %q and keyOf(%q) = %q, want them the same: %t", folder, keyOf(folder), other, keyOf(other), isOne)
	}
	if runtime.GOOS != "windows" {
		return
	}
	drive, rest := filepath.VolumeName(folder), folder[len(filepath.VolumeName(folder)):]
	for _, path := range []string{rest, `\gone\Shop`} {
		if lower, upper := keyOf(strings.ToLower(drive)+path), keyOf(strings.ToUpper(drive)+path); lower != upper {
			t.Errorf("the keys of %s are %q and %q by the case of its drive, want one", path, lower, upper)
		}
	}
}
