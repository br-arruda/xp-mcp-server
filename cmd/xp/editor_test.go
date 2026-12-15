package main_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestEditWithoutFieldFlagsOpensTheEditorOnTheTitleAndTheDocumentAsYAMLAndWritesTheChange(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "1", "First")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--theme", "CLI", "--origin", "review", "--points", "2",
		"--criterion", "It works.", "--criterion", "Line one\nline two", "1", "Story one")
	seen := filepath.Join(t.TempDir(), "seen.yaml")
	standInEditor(t, `cp "$1" `+seen+`; sed -i 's/Story one/Edited/; s/It works\./It is edited./' "$1"`)

	edited, stderr, status := runXP(t, checkout, "edit", "--project", "feature-a", "1")

	want := "Story 1: Edited\nIteration: 1\nStatus: pending\nPoints: 2\nTheme: CLI\nOrigin: review\n" +
		"Acceptance criteria:\n  - It is edited.\n  - Line one\nline two\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			edited, stderr, status, want)
	}
	opened, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	wantOpened := `title: Story one
document:
  acceptance_criteria:
  - It works.
  - |-
    Line one
    line two
  points: 2
  origin: review
  theme: CLI
`
	if string(opened) != wantOpened {
		t.Errorf("the editor opened\n%s\nwant\n%s", opened, wantOpened)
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

func TestEditOfADoneOrDiscardedItemIsRefusedBeforeTheEditorOpens(t *testing.T) {
	for status, flags := range map[string][]string{"done": nil, "discarded": {"--reason", "Obsolete"}} {
		t.Run(status, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
			projectWithAStory(t, checkout, "feature-a")
			if _, stderr, exit := runXP(t, checkout, slices.Concat([]string{"status"}, flags, []string{"1", status})...); exit != 0 {
				t.Fatalf("xp status %s: error output %q, exit status %d", status, stderr, exit)
			}
			opened := filepath.Join(t.TempDir(), "opened")
			standInEditor(t, "touch "+opened)

			stdout, stderr, exit := runXP(t, checkout, "edit", "1")

			reason := `story "1" is ` + status + " since "
			if stdout != "" || !strings.HasPrefix(stderr, "xp edit: "+reason) ||
				!strings.HasSuffix(stderr, "; a done or discarded story never changes again\n") || exit != 1 {
				t.Errorf("xp edit of a %s story: printed %q, error output %q, exit status %d; want nothing, a refusal starting with %q and 1",
					status, stdout, stderr, exit, reason)
			}
			if _, err := os.Stat(opened); err == nil {
				t.Errorf("xp edit of a %s story opened the editor, want it refused before", status)
			}
		})
	}
}

func TestARefusedChangeFromTheEditorWritesNothingSaysWhyAndKeepsTheTextInAFileWhosePathItPrints(t *testing.T) {
	for _, refusal := range []struct {
		name, script, reason, kept string
	}{
		{"not YAML", `printf 'title: [' > "$1"`, "xp edit: the text is not valid YAML: ", "title: ["},
		{"a broken rule", `sed -i 's/- It works\./- ""/' "$1"`,
			`xp edit: the story field "acceptance_criteria" must be a list of texts that are not empty`, `- ""`},
		{"points out of the scale", `sed -i 's/points: 2/points: 4/' "$1"`,
			`xp edit: the story field "points" is 4 and must be one of 1, 2, 3, 5, 8, 13 or 21`, "points: 4"},
		{"a stale version", binary + ` edit --title Elsewhere 1 > /dev/null; sed -i 's/Story one/Mine/' "$1"`,
			`xp edit: story "1" changed since it was read, and nothing was changed; this is the story now:` + "\n" +
				"Story 1: Elsewhere\nIteration: 1\nStatus: pending\nPoints: 2\nAcceptance criteria:\n  - It works.",
			"title: Mine"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
			projectWithAStory(t, checkout, "feature-a")
			standInEditor(t, refusal.script)

			stdout, stderr, status := runXP(t, checkout, "edit", "1")

			reason, path, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "\nNothing was written; your text is kept in ")
			if !found || !strings.HasPrefix(reason, refusal.reason) || !strings.HasSuffix(path, ".yaml") || stdout != "" || status != 1 {
				t.Fatalf("xp edit refused for %s: printed %q, error output %q, exit status %d; want nothing, %q "+
					"with where the text is kept, and 1", refusal.name, stdout, stderr, status, refusal.reason)
			}
			kept, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(kept), refusal.kept) {
				t.Errorf("the kept text in %s is %q (%v), want it to hold %q", path, kept, err, refusal.kept)
			}
			if shown, _, _ := runXP(t, checkout, "show", "1"); strings.Contains(shown, "Mine") {
				t.Errorf("xp show after a refused edit printed %q, want the edit not written", shown)
			}
		})
	}
}

func TestEditTextWithoutFromOpensTheEditorOnTheTextAndWritesWhatWasSaved(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	story := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	writeText(t, story, "# Context\n")
	seen := filepath.Join(t.TempDir(), "seen.md")
	standInEditor(t, `cp "$1" `+seen+`; printf 'Results.\n' >> "$1"`)

	stdout, stderr, status := runBuiltXP(t, checkout, "edit", "text", "1")

	if want := `The text of story "1" is written in ` + story + ".\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp edit text in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	for path, want := range map[string]string{seen: "# Context\n", story: "# Context\nResults.\n", story + ".previous": "# Context\n"} {
		if content, err := os.ReadFile(path); err != nil || string(content) != want {
			t.Errorf("%s holds %q (%v), want %q", path, content, err, want)
		}
	}
}

func TestEditTextSavedWithoutAChangeOrWithoutAnEditorWritesNothingAndSaysSo(t *testing.T) {
	for _, run := range []struct {
		name, editor, stdout, stderr string
		status                       int
	}{
		{"unchanged", "true", `Nothing changed in the text of iteration "1"; nothing was written.` + "\n", "", 0},
		{"no editor", "", "", "xp edit: there is no editor to open; set EDITOR, or give the text with --from\n", 1},
	} {
		t.Run(run.name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
			projectWithAStory(t, checkout, "feature-a")
			standInEditor(t, run.editor)
			if run.editor == "" {
				t.Setenv("EDITOR", "")
			}

			stdout, stderr, status := runXP(t, checkout, "edit", "text", "iteration", "1")

			if stdout != run.stdout || stderr != run.stderr || status != run.status {
				t.Errorf("xp edit text %s: printed %q, error output %q, exit status %d; want %q, %q and %d",
					run.name, stdout, stderr, status, run.stdout, run.stderr, run.status)
			}
			if _, err := os.Stat(textsOf(home, "feature-a")); err == nil {
				t.Errorf("xp edit text %s wrote the text, want nothing written", run.name)
			}
		})
	}
}

func TestEditTextOfATextChangedWhileTheEditorWasOpenWritesNothingShowsTheTextNowAndKeepsThePersonsText(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	story := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	writeText(t, story, "Read.\n")
	standInEditor(t, `printf 'Theirs.\n' > `+story+`; printf 'Mine.\n' > "$1"`)

	stdout, stderr, status := runBuiltXP(t, checkout, "edit", "text", "1")

	reason, path, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "\nNothing was written; your text is kept in ")
	want := `xp edit: the text of story "1" changed since version 3f15b799424b9449 was read, and nothing was written.` +
		"\nThe text is now in " + story + "."
	if !found || reason != want || !strings.HasSuffix(path, ".md") || stdout != "" || status != 1 {
		t.Fatalf("xp edit text refused: printed %q, error output %q, exit status %d; want nothing, %q with where the text is kept, and 1",
			stdout, stderr, status, want)
	}
	if kept, err := os.ReadFile(path); err != nil || string(kept) != "Mine.\n" {
		t.Errorf("the kept text in %s is %q (%v), want %q", path, kept, err, "Mine.\n")
	}
	if content, err := os.ReadFile(story); err != nil || string(content) != "Theirs.\n" {
		t.Errorf("%s holds %q (%v), want the text saved meanwhile", story, content, err)
	}
}

var systemTempDir = os.TempDir()

func TestATestThatReachesTheEditorWithoutSettingItsOwnFailsAtOnceLeavingNothingInTheSystemTemporaryDirectory(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	reason, kept, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "\nNothing was written; your text is kept in ")
	if want := "xp edit: the editor failed: exit status 97"; reason != want || !found || stdout != "" || status != 1 {
		t.Errorf("xp edit with no editor set by the test: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}
	if filepath.Dir(kept) == systemTempDir {
		t.Errorf("xp edit kept the text in %s, directly in the temporary directory of the system", kept)
	}
}
