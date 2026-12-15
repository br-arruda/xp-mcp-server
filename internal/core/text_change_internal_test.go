package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFileSavedAfterTheTextWasMovedAsideIsNeverOverwrittenAndTheRefusalCarriesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "14a.md")
	if err := os.WriteFile(path, []byte("Read.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { textMovedAside = func() {} })
	textMovedAside = func() {
		if err := os.WriteFile(path, []byte("Saved in an editor.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := Text{Project: "feature-a", Type: "story", Label: "14a", Path: path}

	err := replaceText(text, []byte("Mine.\n"), versionOf([]byte("Read.\n")), false)

	want := staleText(text, []byte("Saved in an editor.\n"), versionOf([]byte("Read.\n")))
	if err == nil || err.Error() != want.Error() {
		t.Errorf("replaceText() error = %v, want %v", err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(filepath.Dir(path), entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got[entry.Name()] = string(content)
	}
	if len(got) != 2 || got["14a.md"] != "Saved in an editor.\n" || got["14a.md.previous"] != "Read.\n" {
		t.Errorf("the files after the refusal are %q, want the saved file in place and what was moved kept as the previous copy", got)
	}
}

func TestAStaleTextThatCannotGoBackBecauseAFileTookItsPlaceIsLeftAsideAndTheRefusalSaysWhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "14a.md")
	if err := os.WriteFile(path, []byte("Changed.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { textMovedAside = func() {} })
	textMovedAside = func() {
		if err := os.WriteFile(path, []byte("Saved in an editor.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := Text{Project: "feature-a", Type: "story", Label: "14a", Path: path}

	err := replaceText(text, []byte("Mine.\n"), versionOf([]byte("Read.\n")), false)

	stale := staleText(text, []byte("Saved in an editor.\n"), versionOf([]byte("Read.\n")))
	prefix := "the text that was in place of " + path + " when the write began is left in "
	aside, refusal, found := strings.Cut(strings.TrimPrefix(fmt.Sprint(err), prefix), ", because another file took its place meanwhile; ")
	if err == nil || !strings.HasPrefix(err.Error(), prefix) || !found || refusal != stale.Error() {
		t.Fatalf("replaceText() error = %v, want %q, where the moved text is, and %v", err, prefix, stale)
	}
	for file, want := range map[string]string{path: "Saved in an editor.\n", aside: "Changed.\n"} {
		if content, err := os.ReadFile(file); err != nil || string(content) != want {
			t.Errorf("%s holds %q (%v), want %q", file, content, err, want)
		}
	}
}
