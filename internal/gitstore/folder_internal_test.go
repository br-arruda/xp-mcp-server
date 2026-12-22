package gitstore

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// A join that a killed command left goes on from what the folder has, which on Windows keeps no executable bit and may
// hold a link as a file with where it leads.
func TestOnWindowsAFileIsAsGitHasItWhenItHoldsTheSameWhateverItsMode(t *testing.T) {
	for windows, want := range map[bool]bool{true: true, false: false} {
		t.Cleanup(system.Pretend(windows))
		for _, mode := range []string{executable, link} {
			if got := (content{mode: "100644", text: []byte("a")}).is(content{mode: mode, text: []byte("a")}); got != want {
				t.Errorf("on Windows %v, a file is as one of %s with the same text: %v, want %v", windows, mode, got, want)
			}
		}
		for _, other := range []content{{mode: "100755", text: []byte("b")}, {mode: folder}, {}} {
			if (content{mode: "100644", text: []byte("a")}).is(other) {
				t.Errorf("on Windows %v, a file is as %+v", windows, other)
			}
		}
	}
}
