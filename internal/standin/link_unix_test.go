//go:build unix

package standin_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// A system may say that a program called through a link is the link, and what the test told is beside the program.
func TestAStandInCalledThroughALinkDoesWhatItsTestTold(t *testing.T) {
	tool := standin.Program(t, filepath.Join(t.TempDir(), "tool"), func(call *standin.Call) standin.Then {
		call.Say("told\n")
		return standin.Exit(4)
	})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(tool, link); err != nil {
		t.Fatal(err)
	}

	said, _, status := run(t, link)
	saidHere, _, statusHere, _ := standin.CallHere(link)

	if said != "told\n" || status != 4 || saidHere != "told\n" || statusHere != 4 {
		t.Errorf("through a link the stand-in said %q and ended with %d, and %q and %d as the link itself; want what the test told, and 4", said, status, saidHere, statusHere)
	}
}
