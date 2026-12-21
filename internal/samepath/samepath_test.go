package samepath_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/samepath"
)

func TestTwoPathsAreOfTheSameFolderWhereTheSystemSaysSoWhateverTheCaseOfTheirLetters(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Records")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(folder), "Other")
	onWindows := runtime.GOOS == "windows"
	for _, test := range []struct {
		one, other string
		same       bool
	}{
		{folder, folder, true},
		{folder, strings.ToLower(folder), onWindows},
		{strings.ToUpper(folder), strings.ToLower(folder), onWindows},
		{filepath.Join(folder, "Gone"), filepath.Join(folder, "gone"), onWindows},
		{folder, other, false},
		{folder, folder + "s", false},
	} {
		if got := samepath.Is(test.one, test.other); got != test.same {
			t.Errorf("Is(%q, %q) = %t, want %t", test.one, test.other, got, test.same)
		}
	}
}
