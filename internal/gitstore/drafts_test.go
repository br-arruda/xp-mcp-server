package gitstore_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestADraftIsInNoCommitNoExchangeAndNoStatus(t *testing.T) {
	here, there, _ := twoHosts(t)
	draft := writeDraft(t, here)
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
	if content, err := os.ReadFile(draft); filepath.Dir(draft) != filepath.Join(here.root, ".drafts") || err != nil || string(content) != "mine" {
		t.Errorf("%s has %q (%v), want it as it was written, in .drafts", draft, content, err)
	}
}

func writeDraft(t *testing.T, h host) string {
	t.Helper()
	draft, err := h.NewDraft("sample-story-1-*.md")
	if err != nil {
		t.Fatal(err)
	}
	_, wrote := draft.WriteString("mine")
	if err := errors.Join(wrote, draft.Close()); err != nil {
		t.Fatal(err)
	}
	return draft.Name()
}

func TestTheDraftsAreIgnoredOnceAndWhatThePersonIgnoresStays(t *testing.T) {
	here, _, _ := twoHosts(t)
	exclude := filepath.Join(here.root, ".git/info/exclude")
	for before, want := range map[string]string{
		"": "/.drafts/\n", "*.swp": "*.swp\n/.drafts/\n", "# mine\n*.swp\n": "# mine\n*.swp\n/.drafts/\n",
	} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(exclude), 0o700), os.WriteFile(exclude, []byte(before), 0o600)); err != nil {
			t.Fatal(err)
		}

		writeDraft(t, here)
		writeDraft(t, here)

		if got, err := os.ReadFile(exclude); err != nil || string(got) != want {
			t.Errorf("info/exclude = %q (%v), want %q", got, err, want)
		}
	}
}
