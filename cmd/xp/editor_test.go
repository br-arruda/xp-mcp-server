package main_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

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

func TestEditWithoutFieldFlagsOpensTheEditorOnTheWholeFileAndWritesWhatWasSavedInOneCommit(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "First")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--theme", "CLI", "--points", "2",
		"--acceptance-criteria", "- [x] It works.\n- [ ] It is fast.", "Story one")
	before := mustRead(t, recordPath("feature-a/it01/S001.md"))
	seen := filepath.Join(t.TempDir(), "seen.md")
	standInEditor(t, `cp "$1" `+seen+`; sed -i 's/Story one/Edited/; s/It works\./It is edited./; s/theme: CLI/origin: review/' "$1"; printf '\n## Notes\n' >> "$1"`)

	edited, stderr, status := runXP(t, checkout, "edit", "--project", "feature-a", "1")

	want := "# Story 1: Edited\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n- **Origin:** review\n- **File:** " + recordPath("feature-a/it01/S001.md") +
		"\n\n## Acceptance criteria\n\n- [x] It is edited.\n- [ ] It is fast.\n\n## Notes\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			edited, stderr, status, want)
	}
	if opened := mustRead(t, seen); opened != before {
		t.Errorf("the editor opened\n%s\nwant the file as it is\n%s", opened, before)
	}
	if written := mustRead(t, recordPath("feature-a/it01/S001.md")); !strings.HasSuffix(written, "- [ ] It is fast.\n\n## Notes\n") {
		t.Errorf("the file is\n%s\nwant the notes at its end", written)
	}
	log := gittest.Git(t, filepath.Dir(recordPath("feature-a")), "log", "-1", "--format=%s")
	if want := "feature-a it01: S001 origin, theme, title, text changed\n"; log != want {
		t.Errorf("the commit says %q, want %q", log, want)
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

func TestADoneOrDiscardedItemOpensAndOnlyItsProseIsWritten(t *testing.T) {
	for status, flags := range map[string][]string{"done": {"--decisions", "none", "--result", "It is kept."}, "discarded": {"--reason", "Obsolete"}} {
		t.Run(status, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			mustRun(t, checkout, slices.Concat([]string{"status"}, flags, []string{"1", status})...)
			before := mustRead(t, recordPath("feature-a/it01/S001.md"))
			standInEditor(t, `sed -i 's/Story one/Edited/' "$1"`)

			stdout, stderr, exit := runXP(t, checkout, "edit", "1")

			if stdout != "" || !strings.HasPrefix(stderr, "xp edit: story 1 is "+status+" since ") ||
				!strings.Contains(stderr, "; a done or discarded story never changes again; its text may still change outside its sections") || exit != 1 {
				t.Errorf("xp edit of the title of a %s story: printed %q, error output %q, exit status %d; want a refusal and 1", status, stdout, stderr, exit)
			}
			standInEditor(t, `printf '\n## Notes\n' >> "$1"`)
			mustRun(t, checkout, "edit", "1")
			if now := mustRead(t, recordPath("feature-a/it01/S001.md")); now != before+"\n## Notes\n" {
				t.Errorf("the file is\n%s\nwant only the notes added to\n%s", now, before)
			}
		})
	}
}

func TestARefusedChangeFromTheEditorWritesNothingSaysWhyAndKeepsTheTextInAFileWhosePathItPrints(t *testing.T) {
	for _, refusal := range []struct {
		name, script, reason, kept string
	}{
		{"not YAML", `sed -i 's/^title: .*/title: [/' "$1"`, "xp edit: line 4: this line is not valid YAML", "title: [\n"},
		{"a broken rule", `sed -i '/It works\./d' "$1"`, `xp edit: line 9: the section "## Acceptance criteria" is empty`, "## Acceptance criteria"},
		{"a field of another type", `sed -i 's/^points:/time_box: 2h\n&/' "$1"`, `xp edit: line 4: a story has no field "time_box"`, "time_box: 2h"},
		{"points out of the scale", `sed -i 's/points: 2/points: 4/' "$1"`,
			`xp edit: line 4: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21`, "points: 4"},
		{"a status", `sed -i 's/status: pending/status: done/' "$1"`,
			`xp edit: line 3: the field "status" is written by xp alone; put back "pending"; "xp status 1 <status>" changes it`, "status: done"},
		{"a stale version", binary + ` edit --title Elsewhere 1 > /dev/null; sed -i 's/Story one/Mine/' "$1"`,
			`xp edit: story 1 changed since it was read, and nothing was changed; this is `, "title: Mine"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			standInEditor(t, refusal.script)

			stdout, stderr, status := runXP(t, checkout, "edit", "1")

			reason, path, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "\nNothing was written; your text is kept in ")
			if !found || !strings.HasPrefix(reason, refusal.reason) || !strings.HasSuffix(path, ".md") || stdout != "" || status != 1 {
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
	if name := `^feature-a-story-1-\d{8}-\d{6}-\d+\.md$`; status != 1 || filepath.Dir(refused) != usual ||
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
	if _, stderr, status := runXP(t, checkout, "create", "project", "feature-b"); status != 0 {
		t.Fatal(stderr)
	}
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
	version := versionOfText(t, checkout)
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

// editorOfManyOpenings does one script in each opening, and keeps in a file what each of them showed.
func editorOfManyOpenings(t *testing.T, scripts ...string) (seen func(opening int) string) {
	t.Helper()
	folder := t.TempDir()
	script := `n=$(($(cat ` + folder + `/count 2>/dev/null || echo 0) + 1)); echo $n > ` + folder + `/count; cp -r "$1" ` + folder + `/$n; case $n in` + "\n"
	for n, each := range scripts {
		script += fmt.Sprintf("%d) %s ;;\n", n+1, each)
	}
	standInEditor(t, script+"*) exit 98 ;; esac")
	return func(opening int) string { return mustRead(t, filepath.Join(folder, fmt.Sprint(opening))) }
}

const reasonAbove = "# xp: story 1 was not written. Correct this and save, or close it as it is to leave, with your text kept. These lines are taken out.\n"

func TestARefusedTextOpensAgainWithTheReasonAboveUntilItIsCorrected(t *testing.T) {
	styledTerminal(t)
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before := mustRead(t, recordPath("feature-a/it01/S001.md"))
	seen := editorOfManyOpenings(t,
		`sed -i 's/points: 2/points: 4/; s/It works/It is edited/' "$1"; printf '# xp: mine\n' >> "$1"`,
		// Above the reason, and then on it.
		`sed -i 's/points: 4/points: 5/; 1s/^/\n/' "$1"`,
		`sed -i '1s/not written/written/; 3d; s/^title: .*/title: Edited/' "$1"`)

	printed, status := atATerminal(t, checkout, "", "edit 1")

	checkSeen(t, printed, status, 0, "Story 1: Edited ")
	refused := strings.NewReplacer("points: 2", "points: 4", "It works", "It is edited").Replace(before) + "# xp: mine\n"
	if want := reasonAbove + "# xp: line 6: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21\n" + refused; seen(2) != want {
		t.Errorf("the second opening showed\n%s\nwant\n%s", seen(2), want)
	}
	above := "\n" + strings.Replace(refused, "points: 4", "points: 5", 1)
	if want := reasonAbove + "# xp: line 3: the file must start with a line ---, followed by its fields and by another line ---\n" + above; seen(3) != want {
		t.Errorf("the third opening showed\n%s\nwant\n%s", seen(3), want)
	}
	written := mustRead(t, recordPath("feature-a/it01/S001.md"))
	if strings.Count(written, "# xp: ") != 1 || !strings.HasPrefix(written, "---\ntitle: Edited\n") || !strings.HasSuffix(written, "It is edited.\n# xp: mine\n") {
		t.Errorf("the file is\n%s\nwant no line of the reason, and the one of the person", written)
	}
	checkDrafts(t)
}

func TestARefusedTextThatIsLeftAsItIsStaysInItsFileWithoutTheReason(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before := mustRead(t, recordPath("feature-a/it01/S001.md"))
	for script, says := range map[string]string{
		"true": "xp edit: line 4: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21\n", "exit 3": "xp edit: the editor failed: exit status 3\n",
	} {
		editorOfManyOpenings(t, `sed -i 's/points: 2/points: 4/' "$1"`, script)

		// The editor of the test returns at once, so xp waits for Enter.
		printed, status := atATerminal(t, checkout, "\n", "edit 1")

		checkSeen(t, printed, status, 1, says+"Nothing was written; your text is kept in ")
		_, kept, _ := strings.Cut(strings.TrimSuffix(printed, "\n"), "kept in ")
		if text, want := mustRead(t, kept), strings.Replace(before, "points: 2", "points: 4", 1); text != want {
			t.Errorf("the text that is kept is\n%s\nwant\n%s", text, want)
		}
		if now := mustRead(t, recordPath("feature-a/it01/S001.md")); now != before {
			t.Errorf("the file is\n%s\nwant it as it was", now)
		}
		if err := os.Remove(kept); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAFileThatIsGoneWhenTheEditorClosesIsNotSaidToBeKept(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	standInEditor(t, `rm "$1"`)

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if want := "xp edit: the file was gone when the editor closed\nNothing was written\n"; stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp edit: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
	}
	checkDrafts(t)
}

func TestARefusedTextWhoseFileIsGoneAfterTheSecondOpeningIsPutBack(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	want := strings.Replace(mustRead(t, recordPath("feature-a/it01/S001.md")), "points: 2", "points: 4", 1)
	editorOfManyOpenings(t, `sed -i 's/points: 2/points: 4/' "$1"`, `rm "$1"`)

	printed, status := atATerminal(t, checkout, "", "edit 1")

	checkSeen(t, printed, status, 1, "xp edit: the file was gone when the editor closed\nNothing was written; your text is kept in ")
	_, kept, _ := strings.Cut(strings.TrimSuffix(printed, "\n"), "kept in ")
	if text := mustRead(t, kept); text != want {
		t.Errorf("the text that is kept is\n%s\nwant\n%s", text, want)
	}
}

func TestAnItemThatChangedMeanwhileDoesNotOpenAgain(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	editorOfManyOpenings(t, `sed -i 's/points: 2/points: 4/' "$1"`, binary+` edit --title Theirs 1 > /dev/null; sed -i 's/points: 4/points: 5/' "$1"`)

	printed, status := atATerminal(t, checkout, "", "edit 1")

	checkSeen(t, printed, status, 1, "story 1 changed since it was read, and nothing was changed; this is "+recordPath("feature-a/it01/S001.md")+" now:\n---\ntitle: Theirs\n",
		"\nNothing was written; your text is kept in ")
}

func TestTheTextAloneOpensAgainToo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	seen := editorOfManyOpenings(t, `sed -i 's/^## .*/## Criteria/' "$1"`, `sed -i 's/^## .*/## Acceptance criteria/; s/It works/It is edited/' "$1"`)

	printed, status := atATerminal(t, checkout, "", "edit text 1")

	checkSeen(t, printed, status, 0, "The text of story 1 is written in ")
	if want := "# xp: the section \"## Acceptance criteria\" is missing; write its heading and, below it, its text\n\n## Criteria\n"; !strings.Contains(seen(2), want) {
		t.Errorf("the second opening showed\n%s\nwant %q", seen(2), want)
	}
	checkBody(t, recordPath("feature-a/it01/S001.md"), strings.Replace(storyText, "It works", "It is edited", 1))
}

func checkDrafts(t *testing.T, want ...string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".local/share/xp/.drafts/*"))
	if err != nil || !slices.Equal(left, want) {
		t.Errorf("the drafts are %v (%v), want %v", left, err, want)
	}
}

// enterOnceThere is a person who presses Enter only when a file is there.
type enterOnceThere struct {
	path    string
	pressed bool
}

func (e *enterOnceThere) Read(p []byte) (int, error) {
	if e.pressed {
		return 0, io.EOF
	}
	for range 500 {
		if _, err := os.Stat(e.path); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.pressed = true
	return copy(p, "\n"), nil
}

func TestAnEditorThatReturnsAtOnceMakesXPWaitForEnter(t *testing.T) {
	styledTerminal(t)
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	saved := filepath.Join(t.TempDir(), "saved")
	opened := filepath.Join(t.TempDir(), "opened")
	standInEditor(t, `printf '%s' "$1" > `+opened+`; (sleep 0.5; sed -i 's/Story one/Edited/' "$1"; touch `+saved+`) > /dev/null 2>&1 &`)

	printed, status := atATerminalWith(t, checkout, &enterOnceThere{path: saved}, "edit 1")

	checkSeen(t, printed, status, 0, "The editor returned at once, with nothing changed. When you have saved and closed "+mustRead(t, opened)+
		", press Enter here (with an EDITOR that waits, such as \"codium --wait\", there is no need to).\n", "Story 1: Edited ")
	checkDrafts(t)
}

func TestAnEditorThatWasOpenForAWhileMakesNobodyWait(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	standInEditor(t, "sleep 3")

	printed, status := atATerminal(t, checkout, "", "edit 1")

	checkSeen(t, printed, status, 0, "Nothing changed in story 1; nothing was written.\n")
	if strings.Contains(printed, "Enter") {
		t.Errorf("xp edit printed %q, want no waiting", printed)
	}
}

func TestAnItemFileThatBecameALinkIsGoneAndItsTargetStays(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mine := filepath.Join(os.Getenv("HOME"), "mine.md")
	for name, scripts := range map[string][]string{
		"at once":                           {`ln -sf ` + mine + ` "$1"`},
		"after a refusal, with its text in": {`sed -i 's/points: 2/points: 4/; s/It works/It is edited/' "$1"`, `ln -sf ` + mine + ` "$1"`},
	} {
		t.Run(name, func(t *testing.T) {
			mustWrite(t, mine, "mine")
			editorOfManyOpenings(t, scripts...)

			printed, status := atATerminal(t, checkout, "", "edit 1")

			checkSeen(t, printed, status, 1, "the file was gone when the editor closed")
			if content := mustRead(t, mine); content != "mine" {
				t.Errorf("the target of the link is %q", content)
			}
			if len(scripts) == 1 {
				return
			}
			_, path, _ := strings.Cut(strings.TrimSpace(printed), keptIn)
			if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || !strings.Contains(mustRead(t, path), "It is edited") {
				t.Errorf("the copy is %v (%v), want a file with the text that was refused", info, err)
			}
		})
	}
}

// styledTerminal is one that shows the style, wherever the tests run.
func styledTerminal(t *testing.T) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("XP_STYLE", "none")
}
