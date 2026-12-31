package main_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// edit is what a stand-in editor does in one call, with the file or the folder that xp opened, and the status that it
// ends with.
type edit = func(call *standin.Call) (status int)

// standInEditor makes the editor of the person one that does each edit after the other, and ends as the last of them.
func standInEditor(t *testing.T, edits ...edit) {
	t.Helper()
	standInEditorThat(t, func(call *standin.Call) standin.Then {
		status := 0
		for _, edit := range edits {
			status = edit(call)
		}
		return standin.Exit(status)
	})
}

// standInEditorThat makes the editor of the person a program that does the play.
func standInEditorThat(t *testing.T, play standin.Play) {
	t.Helper()
	t.Setenv("EDITOR", standin.Program(t, filepath.Join(t.TempDir(), "editor"), play))
	t.Setenv("TMPDIR", t.TempDir())
}

// openedBy answers the path that xp gave the editor, or the one of a name inside the folder that it gave.
func openedBy(call *standin.Call, name string) string {
	return filepath.Join(call.Path(call.Args[len(call.Args)-1]), name)
}

// did answers the status of an edit, and tells the test what the edit could not do.
func did(t *testing.T, err error) (status int) {
	if err != nil {
		t.Errorf("the stand-in editor: %v", err)
		return 1
	}
	return 0
}

// rewrites is an edit that changes the text of the file of that name in the folder that was opened; with no name, of
// the file that was opened.
func rewrites(t *testing.T, name string, change func(text string) string) edit {
	return func(call *standin.Call) int {
		text, err := os.ReadFile(openedBy(call, name))
		if err == nil {
			err = os.WriteFile(openedBy(call, name), []byte(change(string(text))), 0o600)
		}
		return did(t, err)
	}
}

// replaces is an edit that puts, once in each line, the second text of each pair in the place of the first.
func replaces(t *testing.T, name string, pairs ...string) edit {
	return rewrites(t, name, func(text string) string {
		lines := strings.Split(text, "\n")
		for at := range lines {
			for pair := 0; pair < len(pairs); pair += 2 {
				lines[at] = strings.Replace(lines[at], pairs[pair], pairs[pair+1], 1)
			}
		}
		return strings.Join(lines, "\n")
	})
}

// adds is an edit that writes the text at the end of the file, which need not be there.
func adds(t *testing.T, name, text string) edit {
	return func(call *standin.Call) int { return did(t, appendTo(openedBy(call, name), text)) }
}

// writes is an edit that makes the text the whole of the file.
func writes(t *testing.T, name, text string) edit {
	return func(call *standin.Call) int { return did(t, os.WriteFile(openedBy(call, name), []byte(text), 0o600)) }
}

// copiesTo is an edit that keeps elsewhere what was opened, a file or a whole folder, as it is in that call.
func copiesTo(t *testing.T, name, to string) edit {
	return func(call *standin.Call) int { return did(t, copyAll(openedBy(call, name), to)) }
}

func copyAll(from, to string) error {
	if info, err := os.Stat(from); err != nil || info.IsDir() {
		return errors.Join(err, os.CopyFS(to, os.DirFS(from)))
	}
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, content, 0o600)
}

// notesIn is an edit that writes in a file the path that xp opened.
func notesIn(t *testing.T, file string) edit {
	return func(call *standin.Call) int { return did(t, os.WriteFile(file, []byte(openedBy(call, "")), 0o600)) }
}

// removes is an edit that takes files and folders away.
func removes(t *testing.T, names ...string) edit {
	return func(call *standin.Call) (status int) {
		for _, name := range names {
			status = did(t, os.RemoveAll(openedBy(call, name)))
		}
		return status
	}
}

// moves is an edit that gives a file or a folder another path, or puts it in the folder at that path.
func moves(t *testing.T, from, to string) edit {
	return func(call *standin.Call) int {
		target := openedBy(call, to)
		if info, err := os.Stat(target); err == nil && info.IsDir() {
			target = filepath.Join(target, filepath.Base(from))
		}
		return did(t, os.Rename(openedBy(call, from), target))
	}
}

// linksTo is an edit that puts a link in the place of the name, whatever file is there.
func linksTo(t *testing.T, name, target string) edit {
	return func(call *standin.Call) int {
		_ = os.Remove(openedBy(call, name))
		return did(t, os.Symlink(target, openedBy(call, name)))
	}
}

// runsXP is an edit that runs another command of xp where the editor was called, while the editor is open.
func runsXP(args ...string) edit {
	return func(call *standin.Call) int {
		if _, err := call.Run(binary, args...); err != nil {
			return 1
		}
		return 0
	}
}

// endsWith is an edit that changes nothing, of an editor that ends with the status.
func endsWith(status int) edit {
	return func(*standin.Call) int { return status }
}

// afterItReturned makes an editor that returns at once, as one that hands the file to a window that is already
// open, and whose edits are saved later.
func afterItReturned(wait time.Duration, edits ...edit) edit {
	return func(call *standin.Call) int {
		go func() {
			time.Sleep(wait)
			for _, edit := range edits {
				edit(call)
			}
		}()
		return 0
	}
}

func TestEditWithoutFieldFlagsOpensTheEditorOnTheWholeFileAndWritesWhatWasSavedInOneCommit(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "iteration", "First")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--tags", "cli", "--points", "2",
		"--acceptance-criteria", "- [x] It works.\n- [ ] It is fast.", "Story one")
	before := mustRead(t, recordPath("feature-a/stories/S001.md"))
	seen := filepath.Join(t.TempDir(), "seen.md")
	standInEditor(t, copiesTo(t, "", seen), replaces(t, "", "Story one", "Edited", "It works.", "It is edited.", "tags: [cli]", "origin: review"), adds(t, "", "\n## Notes\n"))

	edited, stderr, status := runXP(t, checkout, "edit", "--project", "feature-a", "1")

	want := "# Story 1: Edited\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n- **Origin:** review\n- **File:** " + xp.Inline(recordPath("feature-a/stories/S001.md")) +
		"\n\n## Acceptance criteria\n\n- [x] It is edited.\n- [ ] It is fast.\n\n## Notes\n"
	if edited != want || stderr != "" || status != 0 {
		t.Errorf("xp edit in the editor: printed %q, error output %q, exit status %d; want %q, nothing and 0",
			edited, stderr, status, want)
	}
	if opened := mustRead(t, seen); opened != before {
		t.Errorf("the editor opened\n%s\nwant the file as it is\n%s", opened, before)
	}
	if written := mustRead(t, recordPath("feature-a/stories/S001.md")); !strings.HasSuffix(written, "- [ ] It is fast.\n\n## Notes\n") {
		t.Errorf("the file is\n%s\nwant the notes at its end", written)
	}
	log := gittest.Git(t, filepath.Dir(recordPath("feature-a")), "log", "-1", "--format=%s")
	if want := "feature-a it01: S001 origin, tags, title, text changed\n"; log != want {
		t.Errorf("the commit says %q, want %q", log, want)
	}
}

func TestEditInTheEditorSavedWithoutAChangeWritesNothingAndSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before, _, _ := runXP(t, checkout, "show", "1")
	standInEditor(t)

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

	want := "xp edit: there is no editor to open; name one with command and args in the table [editor] of " + configFile() +
		", or set VISUAL or EDITOR, or give the fields to change as flags\n"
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
			before := mustRead(t, recordPath("feature-a/stories/S001.md"))
			standInEditor(t, replaces(t, "", "Story one", "Edited"))

			stdout, stderr, exit := runXP(t, checkout, "edit", "1")

			if stdout != "" || !strings.HasPrefix(stderr, "xp edit: story 1 is "+status+" since ") ||
				!strings.Contains(stderr, "; a done or discarded story never changes again; its text may still change outside its sections") || exit != 1 {
				t.Errorf("xp edit of the title of a %s story: printed %q, error output %q, exit status %d; want a refusal and 1", status, stdout, stderr, exit)
			}
			standInEditor(t, adds(t, "", "\n## Notes\n"))
			mustRun(t, checkout, "edit", "1")
			if now := mustRead(t, recordPath("feature-a/stories/S001.md")); now != before+"\n## Notes\n" {
				t.Errorf("the file is\n%s\nwant only the notes added to\n%s", now, before)
			}
		})
	}
}

func TestARefusedChangeFromTheEditorWritesNothingSaysWhyAndKeepsTheTextInAFileWhosePathItPrints(t *testing.T) {
	for _, refusal := range []struct {
		name         string
		edits        []edit
		reason, kept string
	}{
		{"not YAML", []edit{replaces(t, "", "points: 2", "points: [")}, "xp edit: line 6: this line is not valid YAML", "points: [\n"},
		{"a broken rule", []edit{rewrites(t, "", func(text string) string { return strings.Replace(text, "- [x] It works.\n", "", 1) })}, `xp edit: line 10: the section "## Acceptance criteria" is empty`, "## Acceptance criteria"},
		{"a field of another type", []edit{replaces(t, "", "points:", "time_box: 2h\npoints:")}, `xp edit: line 4: a story has no field "time_box"`, "time_box: 2h"},
		{"points out of the scale", []edit{replaces(t, "", "points: 2", "points: 4")},
			`xp edit: line 4: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21`, "points: 4"},
		{"a status", []edit{replaces(t, "", "status: pending", "status: done")},
			`xp edit: line 2: the field "status" is written by xp alone; put back "pending"; "xp status 1 <status>" changes it`, "status: done"},
		{"a stale version", []edit{runsXP("edit", "--title", "Elsewhere", "1"), replaces(t, "", "Story one", "Mine")},
			`xp edit: story 1 changed since it was read, and nothing was changed; this is `, "# Mine"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			standInEditor(t, refusal.edits...)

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
	open := func(edit edit, args ...string) (path string, status int) {
		standInEditor(t, notesIn(t, seen), edit)
		_, _, status = runXP(t, checkout, append([]string{"edit"}, args...)...)
		return mustRead(t, seen), status
	}

	refused, status := open(writes(t, "", "points: ["), "1")
	if name := `^feature-a-story-1-\d{8}-\d{6}-\d+\.md$`; status != 1 || filepath.Dir(refused) != usual ||
		!regexp.MustCompile(name).MatchString(filepath.Base(refused)) {
		t.Errorf("the editor opened %s (exit status %d), want a draft in %s with a name as %s", refused, status, usual, name)
	}
	// Windows keeps no such mode; there the draft is in the home of the person.
	for path, want := range map[string]os.FileMode{usual: 0o700, refused: 0o600} {
		if info, err := os.Stat(path); err != nil || !system.Windows() && info.Mode().Perm() != want {
			t.Errorf("%s is %v (%v), want the mode %v", path, info, err, want)
		}
	}
	for _, saved := range []struct {
		edit edit
		args []string
	}{{endsWith(0), []string{"1"}}, {adds(t, "", "More.\n"), []string{"text", "iteration", "1"}}} {
		args := saved.args
		opened, status := open(saved.edit, args...)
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
	opened, _ := open(endsWith(1), "text", "iteration", "--project", "feature-b", "1")
	if left := names(filepath.Join(other, ".drafts")); len(left) != 1 || filepath.Join(other, ".drafts", left[0]) != opened ||
		!strings.HasPrefix(left[0], "feature-b-iteration-1-") || !strings.HasSuffix(left[0], ".md") {
		t.Errorf("the drafts of the folder of feature-b are %v, want the one that the editor opened, %s", left, opened)
	}
}

func TestEditTextWithoutFromOpensTheEditorOnTheTextAndWritesWhatWasSaved(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	seen := filepath.Join(t.TempDir(), "seen.md")
	standInEditor(t, copiesTo(t, "", seen), adds(t, "", "\n## Results\n"))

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
		{"unchanged", "one that changes nothing", `Nothing changed in the text of iteration 1; nothing was written.` + "\n", "", 0},
		{"no editor", "", "", "xp edit: there is no editor to open; name one with command and args in the table [editor] of %s, or set VISUAL or EDITOR, " +
			"or give the text with --from\n", 1},
	} {
		t.Run(run.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			if strings.Contains(run.stderr, "%s") {
				run.stderr = fmt.Sprintf(run.stderr, configFile())
			}
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			standInEditor(t)
			if run.editor == "" {
				t.Setenv("EDITOR", "")
			}

			stdout, stderr, status := runXP(t, checkout, "edit", "text", "iteration", "1")

			if stdout != run.stdout || stderr != run.stderr || status != run.status {
				t.Errorf("xp edit text %s: printed %q, error output %q, exit status %d; want %q, %q and %d",
					run.name, stdout, stderr, status, run.stdout, run.stderr, run.status)
			}
			checkBody(t, recordPath("feature-a/iterations/01.md"), "")
		})
	}
}

func TestEditTextOfATextChangedWhileTheEditorWasOpenWritesNothingAndKeepsThePersonsText(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	version := versionOfText(t, checkout)
	standInEditor(t, func(*standin.Call) int { return did(t, appendTo(story, "Theirs.\n")) }, writes(t, "", "Mine.\n"))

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
	if !strings.HasPrefix(kept, home+string(filepath.Separator)) {
		t.Errorf("xp edit kept the text in %s, out of the home of the test", kept)
	}
}

// editorOfManyOpenings does one edit in each opening, and keeps what each of them showed.
func editorOfManyOpenings(t *testing.T, openings ...edit) (seen func(opening int) string) {
	t.Helper()
	folder := t.TempDir()
	var count atomic.Int64
	standInEditor(t, func(call *standin.Call) int {
		opening := int(count.Add(1))
		if status := copiesTo(t, "", filepath.Join(folder, fmt.Sprint(opening)))(call); status != 0 || opening > len(openings) {
			return 98
		}
		return openings[opening-1](call)
	})
	return func(opening int) string { return mustRead(t, filepath.Join(folder, fmt.Sprint(opening))) }
}

// each makes one edit of several, for an opening that does more than one.
func each(edits ...edit) edit {
	return func(call *standin.Call) (status int) {
		for _, edit := range edits {
			status = edit(call)
		}
		return status
	}
}

const reasonAbove = "# xp: story 1 was not written. Correct this and save, or close it as it is to leave, with your text kept. These lines are taken out.\n"

func TestARefusedTextOpensAgainWithTheReasonAboveUntilItIsCorrected(t *testing.T) {
	styledTerminal(t)
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before := mustRead(t, recordPath("feature-a/stories/S001.md"))
	seen := editorOfManyOpenings(t,
		each(replaces(t, "", "points: 2", "points: 4", "It works", "It is edited"), adds(t, "", "# xp: mine\n")),
		// Above the reason, and then on it.
		each(replaces(t, "", "points: 4", "points: 5"), rewrites(t, "", func(text string) string { return "\n" + text })),
		rewrites(t, "", func(text string) string {
			lines := strings.Split(text, "\n")
			lines[0] = strings.Replace(lines[0], "not written", "written", 1)
			return strings.Replace(strings.Join(slices.Delete(lines, 2, 3), "\n"), "# Story one", "# Edited", 1)
		}))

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
	written := mustRead(t, recordPath("feature-a/stories/S001.md"))
	if strings.Count(written, "# xp: ") != 1 || !strings.Contains(written, "\n---\n# Edited\n") || !strings.HasSuffix(written, "It is edited.\n# xp: mine\n") {
		t.Errorf("the file is\n%s\nwant no line of the reason, and the one of the person", written)
	}
	checkDrafts(t)
}

func TestARefusedTextThatIsLeftAsItIsStaysInItsFileWithoutTheReason(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before := mustRead(t, recordPath("feature-a/stories/S001.md"))
	for status, says := range map[int]string{
		0: "xp edit: line 4: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21\n", 3: "xp edit: the editor failed: exit status 3\n",
	} {
		editorOfManyOpenings(t, replaces(t, "", "points: 2", "points: 4"), endsWith(status))

		// The editor of the test returns at once, so xp waits for Enter.
		printed, status := atATerminal(t, checkout, "\n", "edit 1")

		checkSeen(t, printed, status, 1, says+"Nothing was written; your text is kept in ")
		_, kept, _ := strings.Cut(strings.TrimSuffix(printed, "\n"), "kept in ")
		if text, want := mustRead(t, kept), strings.Replace(before, "points: 2", "points: 4", 1); text != want {
			t.Errorf("the text that is kept is\n%s\nwant\n%s", text, want)
		}
		if now := mustRead(t, recordPath("feature-a/stories/S001.md")); now != before {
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
	standInEditor(t, removes(t, ""))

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
	want := strings.Replace(mustRead(t, recordPath("feature-a/stories/S001.md")), "points: 2", "points: 4", 1)
	editorOfManyOpenings(t, replaces(t, "", "points: 2", "points: 4"), removes(t, ""))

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
	editorOfManyOpenings(t, replaces(t, "", "points: 2", "points: 4"), each(runsXP("edit", "--title", "Theirs", "1"), replaces(t, "", "points: 4", "points: 5")))

	printed, status := atATerminal(t, checkout, "", "edit 1")

	checkSeen(t, printed, status, 1, "story 1 changed since it was read, and nothing was changed; this is "+recordPath("feature-a/stories/S001.md")+" now:\n---\nstatus: pending\n",
		"\nNothing was written; your text is kept in ")
}

func TestTheTextAloneOpensAgainToo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	seen := editorOfManyOpenings(t, replaces(t, "", "## Acceptance criteria", "## Criteria"), replaces(t, "", "## Criteria", "## Acceptance criteria", "It works", "It is edited"))

	printed, status := atATerminal(t, checkout, "", "edit text 1")

	checkSeen(t, printed, status, 0, "The text of story 1 is written in ")
	if want := "# xp: the section \"## Acceptance criteria\" is missing; write its heading and, below it, its text\n\n## Criteria\n"; !strings.Contains(seen(2), want) {
		t.Errorf("the second opening showed\n%s\nwant %q", seen(2), want)
	}
	checkBody(t, recordPath("feature-a/stories/S001.md"), strings.Replace(storyText, "It works", "It is edited", 1))
}

func checkDrafts(t *testing.T, want ...string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(gittest.Home(), ".local/share/xp/.drafts/*"))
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
	standInEditor(t, notesIn(t, opened), afterItReturned(500*time.Millisecond, replaces(t, "", "Story one", "Edited"), func(*standin.Call) int { return did(t, appendTo(saved, "")) }))

	printed, status := atATerminalWith(t, checkout, &enterOnceThere{path: saved}, "edit 1")

	checkSeen(t, printed, status, 0, "The editor returned at once, with nothing changed. When you have saved and closed "+mustRead(t, opened)+
		", press Enter here (with an editor that waits, such as \"codium --wait\", there is no need to).\n", "Story 1: Edited ")
	checkDrafts(t)
}

func TestAnEditorThatWasOpenForAWhileMakesNobodyWait(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	standInEditor(t, func(call *standin.Call) int {
		call.Sleep(3 * time.Second)
		return 0
	})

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
	mine := filepath.Join(gittest.Home(), "mine.md")
	for name, scripts := range map[string][]edit{
		"at once":                           {linksTo(t, "", mine)},
		"after a refusal, with its text in": {replaces(t, "", "points: 2", "points: 4", "It works", "It is edited"), linksTo(t, "", mine)},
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

// configFile is where the configuration of the host of the test is.
func configFile() string { return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xp", "config.toml") }

// editorThatHears is an editor that tells what it was called with, and changes nothing.
func editorThatHears(t *testing.T, path string) (program string, heard <-chan []string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	calls := make(chan []string, 1)
	program = standin.Program(t, path, func(call *standin.Call) standin.Then {
		calls <- call.Args
		return standin.Exit(0)
	})
	t.Setenv("TMPDIR", t.TempDir())
	return program, calls
}

// checkHeard checks that the editor was given the arguments, then a file that it opened, which was the draft of the item.
func checkHeard(t *testing.T, heard <-chan []string, args ...string) {
	t.Helper()
	select {
	case got := <-heard:
		file := got[len(got)-1]
		if !slices.Equal(got[:len(got)-1], args) || !strings.HasSuffix(file, ".md") || !strings.Contains(file, filepath.Join(".local", "share", "xp", ".drafts")) {
			t.Errorf("the editor was given %q, want %q and then the draft", got, args)
		}
	default:
		t.Errorf("the editor was not started, want it with %q", args)
	}
}

func TestTheEditorOfTheConfigurationIsStartedWithItsArgumentsAndThenTheFileAndBeforeEDITOR(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	program, heard := editorThatHears(t, filepath.Join(t.TempDir(), "editor"))
	mustWrite(t, configFile(), configOf(t)+"\n[editor]\ncommand = "+strconv.Quote(program)+"\nargs = [\"--wait\", \"a b\", \"it's\"]\n")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if stdout != "Nothing changed in story 1; nothing was written.\n" || stderr != "" || status != 0 {
		t.Errorf("xp edit with the editor of the configuration: printed %q, error output %q, exit status %d", stdout, stderr, status)
	}
	checkHeard(t, heard, "--wait", "a b", "it's")
}

func TestEDITORIsAProgramWhenItIsOneAndOtherwiseXPSplitsItWithItsQuotes(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	program, heard := editorThatHears(t, filepath.Join(t.TempDir(), "my editor", "ed"))

	for value, args := range map[string][]string{program: nil, `"` + program + `" --wait 'a b'`: {"--wait", "a b"}} {
		t.Setenv("EDITOR", value)
		stdout, stderr, status := runXP(t, checkout, "edit", "1")

		if stdout != "Nothing changed in story 1; nothing was written.\n" || stderr != "" || status != 0 {
			t.Errorf("xp edit with EDITOR=%s: printed %q, error output %q, exit status %d", value, stdout, stderr, status)
		}
		checkHeard(t, heard, args...)
	}
}

func TestAnEDITORThatOnlyAShellWouldRunIsRefusedSayingThatXPStartsItWithNoShell(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	t.Setenv("EDITOR", "$HOME/bin/ed --wait")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if !strings.HasPrefix(stderr, `xp edit: the editor "$HOME/bin/ed" of EDITOR="$HOME/bin/ed --wait" cannot be started: `) ||
		!strings.Contains(stderr, "with no shell") || strings.Contains(stderr, "kept in") || stdout != "" || status != 1 {
		t.Errorf("xp edit with EDITOR of a shell: printed %q, error output %q, exit status %d; want the refusal before any draft", stdout, stderr, status)
	}
}

func TestVISUALIsTheEditorBeforeEDITOR(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	program, heard := editorThatHears(t, filepath.Join(t.TempDir(), "visual"))
	t.Setenv("VISUAL", `"`+program+`" --wait`)

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if stdout != "Nothing changed in story 1; nothing was written.\n" || stderr != "" || status != 0 {
		t.Errorf("xp edit with VISUAL and EDITOR: printed %q, error output %q, exit status %d", stdout, stderr, status)
	}
	checkHeard(t, heard, "--wait")
}
