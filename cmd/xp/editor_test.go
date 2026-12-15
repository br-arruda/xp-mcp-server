package main_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func standInEditor(t *testing.T, script string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "editor")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", path)
	t.Setenv("TMPDIR", t.TempDir())
}

func TestEditWithoutFieldFlagsOpensTheEditorOnTheTitleAndTheDocumentAsJSONAndWritesTheChange(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	seen := filepath.Join(t.TempDir(), "seen.json")
	standInEditor(t, `cp "$1" `+seen+`; sed -i 's/Story one/Edited/; s/It works\./It is edited./' "$1"`)

	edited, stderr, status := runXP(t, checkout, "edit", "--project", "feature-a", "1")

	want := "Story 1: Edited\nIteration: 1\nStatus: pending\nPoints: 2\nAcceptance criteria:\n  - It is edited.\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			edited, stderr, status, want)
	}
	opened, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	wantOpened := `{
  "title": "Story one",
  "document": {
    "acceptance_criteria": [
      "It works."
    ],
    "points": 2
  }
}
`
	if string(opened) != wantOpened {
		t.Errorf("the editor opened %q, want %q", opened, wantOpened)
	}
}

func TestEditInTheEditorSavedWithoutAChangeWritesNothingAndSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	before, _, _ := runXP(t, checkout, "show", "1")
	standInEditor(t, "true")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if want := `Nothing changed in story "1"; nothing was written.` + "\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp edit saved unchanged: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if after, _, _ := runXP(t, checkout, "show", "1"); after != before {
		t.Errorf("xp show after an unchanged edit printed %q, want %q", after, before)
	}
}

func TestEditWithoutFieldFlagsAndWithoutAnEditorRefusesSayingToSetItOrToUseTheFlags(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	t.Setenv("EDITOR", "")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	want := "xp edit: there is no editor to open; set EDITOR, or give the fields to change as flags\n"
	if stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp edit without EDITOR: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
	}
}
