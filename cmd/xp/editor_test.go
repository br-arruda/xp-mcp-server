package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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

func TestEditWithoutFieldFlagsOpensTheEditorOnTheFieldsAndTheSectionsAsYAMLAndWritesTheChange(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "First")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--theme", "CLI", "--points", "2",
		"--acceptance-criteria", "- It works.\n- It is fast.", "Story one")
	seen := filepath.Join(t.TempDir(), "seen.yaml")
	standInEditor(t, `cp "$1" `+seen+`; sed -i 's/Story one/Edited/; s/It works\./It is edited./; s/theme: CLI/theme:/; s/origin:/origin: review/' "$1"`)

	edited, stderr, status := runXP(t, checkout, "edit", "--project", "feature-a", "1")

	want := "Story 1: Edited\nIteration: 1\nStatus: pending\nPoints: 2\nOrigin: review\nFile: " + recordPath("feature-a/it01/S001.md") +
		"\n\nAcceptance criteria:\n- It is edited.\n- It is fast.\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			edited, stderr, status, want)
	}
	opened, err := os.ReadFile(seen)
	wantOpened := `title: Story one
acceptance_criteria: |-
  - It works.
  - It is fast.
points: 2
priority:
depends_on:
theme: CLI
origin:
`
	if err != nil || string(opened) != wantOpened {
		t.Errorf("the editor opened\n%s(%v)\nwant\n%s", opened, err, wantOpened)
	}
	log := gittest.Git(t, filepath.Dir(recordPath("feature-a")), "log", "-1", "--format=%s")
	if want := "feature-a it01: S001 acceptance criteria, origin, theme, title changed\n"; log != want {
		t.Errorf("the commit says %q, want only what changed, %q", log, want)
	}
}

func TestEditInTheEditorSavedWithoutAChangeWritesNothingAndSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before, _, _ := runXP(t, checkout, "show", "1")
	standInEditor(t, "true")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if want := `Nothing changed in story 1; nothing was written.` + "\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp edit saved unchanged: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if after, _, _ := runXP(t, checkout, "show", "1"); after != before {
		t.Errorf("xp show after an unchanged edit printed %q, want %q", after, before)
	}
}

func TestEditWithoutFieldFlagsAndWithoutAnEditorRefusesSayingToSetItOrToUseTheFlags(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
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
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			if _, stderr, exit := runXP(t, checkout, slices.Concat([]string{"status"}, flags, []string{"1", status})...); exit != 0 {
				t.Fatalf("xp status %s: error output %q, exit status %d", status, stderr, exit)
			}
			opened := filepath.Join(t.TempDir(), "opened")
			standInEditor(t, "touch "+opened)

			stdout, stderr, exit := runXP(t, checkout, "edit", "1")

			reason := `story 1 is ` + status + " since "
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
		{"not YAML", `printf 'title: [' > "$1"`, "xp edit: the text is not valid YAML", "title: ["},
		{"a broken rule", `sed -i 's/It works\.//' "$1"`, "xp edit: ", "acceptance_criteria:"},
		{"a field of another type", `echo 'time_box: 2h' >> "$1"`, `xp edit: the field "time_box" of a story is not changed here`, "time_box: 2h"},
		{"points out of the scale", `sed -i 's/points: 2/points: 4/' "$1"`,
			`xp edit: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21`, "points: 4"},
		{"a stale version", binary + ` edit --title Elsewhere 1 > /dev/null; sed -i 's/Story one/Mine/' "$1"`,
			`xp edit: story 1 changed since it was read, and nothing was changed; this is the story now:` + "\n" +
				"Story 1: Elsewhere\nIteration: 1\nStatus: pending\nPoints: 2\nFile: ",
			"title: Mine"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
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

func TestTheEditorOpensADraftBesideTheRecordsThatGoesOnlyWhenItIsWrittenOrNothingChanged(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	usual, other := filepath.Join(home, ".local/share/xp/.drafts"), filepath.Join(t.TempDir(), "records")
	seen := filepath.Join(t.TempDir(), "seen")
	names := func(folder string) []string {
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	open := func(script string, args ...string) (path string, status int) {
		standInEditor(t, `printf '%s' "$1" > `+seen+`; `+script)
		_, _, status = runXP(t, checkout, append([]string{"edit"}, args...)...)
		return mustRead(t, seen), status
	}

	refused, status := open(`printf 'title: [' > "$1"`, "1")
	if name := `^feature-a-story-1-\d{8}-\d{6}-\d+\.yaml$`; status != 1 || filepath.Dir(refused) != usual ||
		!regexp.MustCompile(name).MatchString(filepath.Base(refused)) {
		t.Errorf("the editor opened %s (exit status %d), want a draft in %s with a name as %s", refused, status, usual, name)
	}
	for path, want := range map[string]os.FileMode{usual: 0o700, refused: 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s is %v (%v), want the mode %v", path, info, err, want)
		}
	}
	for script, args := range map[string][]string{"true": {"1"}, `echo More. >> "$1"`: {"text", "iteration", "1"}} {
		opened, status := open(script, args...)
		if left := names(usual); status != 0 || filepath.Dir(opened) != usual || !slices.Equal(left, []string{filepath.Base(refused)}) {
			t.Errorf("xp edit %v opened %s (exit status %d) and left %v, want only the draft of before", args, opened, status, left)
		}
	}

	if status := gittest.Git(t, filepath.Dir(usual), "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want nothing of the drafts", status)
	}

	mustWrite(t, filepath.Join(home, ".config/xp/config.toml"), fmt.Sprintf("[projects.\"acme/sample/feature-b\"]\nfolder = %q\n", other)+gittest.Programs(t))
	mustRun(t, checkout, "create", "project", "feature-b")
	mustRun(t, checkout, "create", "iteration", "--project", "feature-b", "First")
	opened, _ := open(`exit 1`, "text", "iteration", "--project", "feature-b", "1")
	if left := names(filepath.Join(other, ".drafts")); len(left) != 1 || filepath.Join(other, ".drafts", left[0]) != opened ||
		!strings.HasPrefix(left[0], "feature-b-iteration-1-") || !strings.HasSuffix(left[0], ".md") {
		t.Errorf("the drafts of the folder of feature-b are %v, want the one that the editor opened, %s", left, opened)
	}
}

func TestEditTextWithoutFromOpensTheEditorOnTheTextAndWritesWhatWasSaved(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/it01/S001.md")
	seen := filepath.Join(t.TempDir(), "seen.md")
	standInEditor(t, `cp "$1" `+seen+`; printf '\n## Results\n' >> "$1"`)

	stdout, stderr, status := runBuiltXP(t, checkout, "edit", "text", "1")

	if want := "The text of story 1 is written in " + story + ".\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp edit text in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if opened, err := os.ReadFile(seen); err != nil || string(opened) != storyText {
		t.Errorf("the editor opened %q (%v), want %q", opened, err, storyText)
	}
	checkBody(t, story, storyText+"\n## Results\n")
}

func TestEditTextSavedWithoutAChangeOrWithoutAnEditorWritesNothingAndSaysSo(t *testing.T) {
	for _, run := range []struct {
		name, editor, stdout, stderr string
		status                       int
	}{
		{"unchanged", "true", `Nothing changed in the text of iteration 1; nothing was written.` + "\n", "", 0},
		{"no editor", "", "", "xp edit: there is no editor to open; set EDITOR, or give the text with --from\n", 1},
	} {
		t.Run(run.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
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
			checkBody(t, recordPath("feature-a/it01/iteration.md"), "")
		})
	}
}

func TestEditTextOfATextChangedWhileTheEditorWasOpenWritesNothingAndKeepsThePersonsText(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/it01/S001.md")
	version := decode(t, mustRun(t, checkout, "show", "text", "--output", "json", "1"))["version"].(string)
	standInEditor(t, `printf 'Theirs.\n' >> `+story+`; printf 'Mine.\n' > "$1"`)

	stdout, stderr, status := runBuiltXP(t, checkout, "edit", "text", "1")

	reason, path, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "\nNothing was written; your text is kept in ")
	want := "xp edit: the text of story 1 changed since version " + version + " was read, and nothing was written." +
		"\nThe text is now in " + story + "."
	if !found || reason != want || !strings.HasSuffix(path, ".md") || stdout != "" || status != 1 {
		t.Fatalf("xp edit text refused: printed %q, error output %q, exit status %d; want nothing, %q with where the text is kept, and 1",
			stdout, stderr, status, want)
	}
	if kept, err := os.ReadFile(path); err != nil || string(kept) != "Mine.\n" {
		t.Errorf("the kept text in %s is %q (%v), want %q", path, kept, err, "Mine.\n")
	}
	checkBody(t, story, storyText+"Theirs.\n")
}

func TestATestThatReachesTheEditorWithoutSettingItsOwnFailsAtOnceLeavingNothingOutOfItsHome(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	reason, kept, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "\nNothing was written; your text is kept in ")
	if want := "xp edit: the editor failed: exit status 97"; reason != want || !found || stdout != "" || status != 1 {
		t.Errorf("xp edit with no editor set by the test: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}
	if !strings.HasPrefix(kept, home+"/") {
		t.Errorf("xp edit kept the text in %s, out of the home of the test", kept)
	}
}
