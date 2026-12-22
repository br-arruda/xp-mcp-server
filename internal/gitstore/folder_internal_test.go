package gitstore

import (
	"errors"
	"os"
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

// Windows makes a link only for an administrator or in its Developer Mode, and git checks it out otherwise as a file.
func TestOnWindowsALinkThatTheSystemRefusesIsWrittenAsGitChecksItOut(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	set(t, &makeLink, func(string, string) error { return errors.New("A required privilege is not held by the client.") })
	w := writer{Store: New(t.TempDir(), "", "")}

	if err := w.create(w.Path("written"), w.Path("link"), content{mode: link, text: []byte("dir/S001.md")}); err != nil {
		t.Fatal(err)
	}

	if text, err := os.ReadFile(w.Path("written")); err != nil || string(text) != "dir/S001.md" {
		t.Errorf("the link was written as %q (%v), want a file that holds where it leads", text, err)
	}
}

func TestOnWindowsWhereALinkLeadsIsReadWithTheSlashesOfGit(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	w := writer{Store: New(t.TempDir(), "", "")}
	if err := os.Symlink(`dir\S001.md`, w.Path("link")); err != nil {
		t.Fatal(err)
	}

	if seen, err := w.look("link"); err != nil || seen.mode != link || string(seen.text) != "dir/S001.md" {
		t.Errorf("look() = %s %q (%v), want a link to dir/S001.md", seen.mode, seen.text, err)
	}
}
