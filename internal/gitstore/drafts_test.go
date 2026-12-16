package gitstore_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestADraftIsInNoCommitNoExchangeAndNoStatusAndWhatThePersonIgnoresStays(t *testing.T) {
	for name, before := range map[string]string{"nothing": "", "a line without its end": "*.swp", "lines": "# mine\n*.swp\n"} {
		t.Run(name, func(t *testing.T) {
			here, there, _ := twoHosts(t)
			exclude := filepath.Join(here.root, ".git/info/exclude")
			if before != "" {
				if err := errors.Join(os.MkdirAll(filepath.Dir(exclude), 0o700), os.WriteFile(exclude, []byte(before), 0o600)); err != nil {
					t.Fatal(err)
				}
			}

			var drafts []string
			for range 2 {
				draft, err := here.NewDraft("sample-story-1-*.md")
				if err != nil {
					t.Fatal(err)
				}
				_, wrote := draft.WriteString("mine")
				if err := errors.Join(wrote, draft.Close()); err != nil {
					t.Fatal(err)
				}
				drafts = append(drafts, draft.Name())
			}
			checkStatus(t, here.root, "")
			mustWrite(t, there.Store, "change 2", "sample/it01/S002.md", titled("theirs"))
			there.mustExchange(t)
			mustWrite(t, here.Store, "change 1", story, titled("mine"))
			here.mustExchange(t)
			there.mustExchange(t)

			checkSame(t, here, there)
			if held := gittest.Git(t, here.root, "log", "--all", "--name-only", "--format="); strings.Contains(held, "draft") {
				t.Errorf("the commits have %q, want no draft", held)
			}
			for _, draft := range drafts {
				if content, err := os.ReadFile(draft); filepath.Dir(draft) != filepath.Join(here.root, ".drafts") || err != nil || string(content) != "mine" {
					t.Errorf("%s has %q (%v), want it as it was written, in .drafts", draft, content, err)
				}
			}
			want := strings.TrimSuffix(before, "\n") + "\n/.drafts/\n"
			if before == "" {
				want = "/.drafts/\n"
			}
			if got, err := os.ReadFile(exclude); err != nil || string(got) != want {
				t.Errorf("info/exclude = %q (%v), want %q", got, err, want)
			}
		})
	}
}
