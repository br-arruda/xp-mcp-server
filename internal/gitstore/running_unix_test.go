//go:build unix

package gitstore_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheSystemSaysTheNameOfEachProcessAndWhoStartedItAlsoWherePSIsWhatTellsIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	git, _ := aGitAtWorkIn(t, gittest.NewCheckout(t, "https://example.com/acme/other.git"))
	here, started := uint32(os.Getpid()), uint32(git.Process.Pid)

	bySystem, byPS, err := gitstore.RunningNow()

	if err != nil {
		t.Fatal(err)
	}
	for how, running := range map[string]map[uint32]gitstore.Running{"the system": bySystem, "ps": byPS} {
		if got, want := running[started], (gitstore.Running{Name: "git", Parent: here}); got != want {
			t.Errorf("%s says of the git that this test started %+v, want %+v", how, got, want)
		}
		// Linux keeps the first 15 letters of a name.
		if got := running[here]; got.Name == "" || !strings.HasPrefix(filepath.Base(os.Args[0]), got.Name) || got.Parent != uint32(os.Getppid()) {
			t.Errorf("%s says of this test %+v, want the name of %s and the parent %d", how, got, os.Args[0], os.Getppid())
		}
	}
}
