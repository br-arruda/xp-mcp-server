package main_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// projectToEdit has the stories 1 to 3 and the spike 4, with its code, in iteration 1, and the empty iteration 2.
func projectToEdit(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	for _, title := range []string{"Story two", "Story three"} {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", title)
	}
	addSpike(t, workspace, "feature-a")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustWrite(t, recordPath("feature-a/spikes/K004/probe.py"), "old")
	mustRun(t, checkout, "edit", "--tags", "cli", "4")
	return checkout
}

const (
	newStory = "---\n---\n# Story new\n\n## Acceptance criteria\n\n- [x] It works.\n"
	keptIn   = "\nNothing was written; your text is kept in "
)

// changeOne is an edit of the first story in the folder of its iteration.
func changeOne(t *testing.T) edit { return replaces(t, "stories/S001.md", "Story one", "Edited") }

// filesIn answers the files of a folder and of the folders inside it, in the order of their bytes, each with a space after it.
func filesIn(folder string) (files string, err error) {
	var found []string
	err = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			inside, _ := filepath.Rel(folder, path)
			found = append(found, filepath.ToSlash(inside)+" ")
		}
		return err
	})
	slices.Sort(found)
	return strings.Join(found, ""), err
}

func countCommits(t *testing.T) int {
	t.Helper()
	return strings.Count(gittest.Git(t, filepath.Join(gittest.Home(), ".local/share/xp/acme"), "log", "--format=%H"), "\n")
}

// keptCopy answers the folder that the last line says the text of the person is in.
func keptCopy(t *testing.T, printed string) string {
	t.Helper()
	_, path, found := strings.Cut(strings.TrimSuffix(printed, "\n"), keptIn)
	if info, err := os.Stat(path); !found || err != nil || !info.IsDir() {
		t.Fatalf("what was seen is\n%s\nwant it to end with the folder where the text is kept (%v)", printed, err)
	}
	return path
}

func TestTheFolderOfAnIterationIsEditedWholeInOneCommit(t *testing.T) {
	checkout := projectToEdit(t)
	mustWrite(t, recordPath("feature-a/spikes/K004/.git/notes.md"), "mine")
	opened := filepath.Join(t.TempDir(), "opened")
	standInEditor(t, func(call *standin.Call) int {
		files, err := filesIn(openedBy(call, ""))
		return did(t, errors.Join(err, os.WriteFile(opened, []byte(openedBy(call, "")+" "+files), 0o600)))
	}, changeOne(t), replaces(t, "stories/S002.md", "works", "is fast"), writes(t, "spikes/K004/probe.py", "new"), writes(t, "stories/new.md", newStory),
		writes(t, "mine.txt", "mine\n"), writes(t, "spikes/K004/.probe.py.swp", ""))
	before := countCommits(t)

	stdout, stderr, status := runBuiltXP(t, checkout, "edit", "--project", "feature-a", "iteration", "1")

	if want := "Spike 4 changed: code.\nStory 1 changed: title.\nStory 2 changed: text.\nStory 5 was created in iteration 1, from stories/new.md.\n"; stdout != want || status != 0 {
		t.Errorf("xp edit iteration printed %q, exit status %d, want %q and 0", stdout, status, want)
	}
	folder, files, _ := strings.Cut(mustRead(t, opened), " ")
	if name := `[/\\]\.drafts[/\\]feature-a-iteration-1-\d{8}-\d{6}-\d+$`; !regexp.MustCompile(name).MatchString(folder) || files != "iterations/01.md spikes/K004/README.md spikes/K004/probe.py stories/S001.md stories/S002.md stories/S003.md " {
		t.Errorf("the editor opened %s with %s, want %s with the records of the iteration", folder, files, name)
	}
	if want := "Warning: not in the copy, because they are not records: spikes/K004/.git\n" +
		"Warning: left out, because they are not records or git ignores them, and kept in " + folder + ": mine.txt, spikes/K004/.probe.py.swp\n"; stderr != want {
		t.Errorf("xp edit iteration said %q, want %q", stderr, want)
	}
	checkDrafts(t, folder)
	if left, err := os.ReadDir(folder); err != nil || len(left) != 2 {
		t.Errorf("the copy has %v (%v), want only what was left out", left, err)
	}
	if after := countCommits(t); after != before+1 || mustRead(t, recordPath("feature-a/spikes/K004/probe.py")) != "new" {
		t.Errorf("%d commits, want %d with the code", after, before+1)
	}
}

func TestWithATitleTheIterationIsRenamedInOneCommitWithNoEditor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	standInEditor(t, endsWith(1))
	before := countCommits(t)

	renamed, stderr, status := runXP(t, checkout, "edit", "iteration", "--title", "Sign up", "1")

	if want := "Iteration 1 is now titled \"Sign up\".\n"; renamed != want || stderr != "" || status != 0 {
		t.Errorf("xp edit iteration --title printed %q, error output %q, exit status %d; want %q, nothing and 0", renamed, stderr, status, want)
	}
	if after := countCommits(t); after != before+1 || !strings.Contains(mustRead(t, recordPath("feature-a/iterations/01.md")), "\n# Sign up\n") {
		t.Errorf("%d commits, want %d with the new title", after, before+1)
	}
	if renamed := mustRun(t, checkout, "edit", "--title", "Sign in", "iteration", "1"); renamed != "Iteration 1 is now titled \"Sign in\".\n" {
		t.Errorf("xp edit --title with the type after the flags printed %q", renamed)
	}
	before++
	for _, withNoNumber := range [][]string{{"edit", "iteration", "--title", "Sign out"}, {"edit", "--title", "Sign out", "iteration"}} {
		if stdout, stderr, status := runXP(t, checkout, withNoNumber...); stdout != "" || !strings.HasPrefix(stderr, "xp edit: needs <number>\nusage: xp <verb>") || status != 2 {
			t.Errorf("xp %q printed %q, error output %.80q, exit status %d; want nothing, the number asked for with the usage and 2", withNoNumber, stdout, stderr, status)
		}
	}
	refusals := map[string][]string{
		`xp edit: the iteration is missing the field "title"` + "\n": {"edit", "iteration", "--title", "", "1"},
	}
	mustRun(t, checkout, "status", "--decisions", "none", "--result", "It works.", "1", "done")
	mustRun(t, checkout, "close", "iteration", "1")
	refusals["xp edit: iteration 1 is closed since "] = []string{"edit", "iteration", "--title", "Late", "1"}
	for want, args := range refusals {
		if stdout, stderr, status := runXP(t, checkout, args...); stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
			t.Errorf("xp %q printed %q, error output %q, exit status %d; want nothing, %q and 1", args, stdout, stderr, status, want)
		}
	}
	if after := countCommits(t); after != before+3 {
		t.Errorf("%d commits, want %d, with none of the refusals", after, before+3)
	}
}

func TestInTheFolderOfAProjectAnotherIterationInTheFieldIsTheItemMoved(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, replaces(t, "stories/S002.md", "iteration: 1", "iteration: 2"), replaces(t, "spikes/K004/README.md", "iteration: 1", "iteration: 2"), replaces(t, "stories/S002.md", "Story two", "Moved"))

	stdout, stderr, status := runXP(t, checkout, "edit", "project", "--output", "json")

	var edited struct {
		Project string
		Records []struct {
			Type, Done, Changed, Path string
			Number, Iteration         int
		}
	}
	if err := json.Unmarshal([]byte(stdout), &edited); err != nil || stderr != "" || status != 0 || len(edited.Records) != 2 {
		t.Fatalf("xp edit project printed %q (%v), error output %q, exit status %d; want two records", stdout, err, stderr, status)
	}
	if story := edited.Records[1]; story.Number != 2 || story.Done != "moved" || story.Iteration != 2 || story.Changed != "title" || story.Path != recordPath("feature-a/stories/S002.md") {
		t.Errorf("the second record is %+v", story)
	}
	if mustRead(t, recordPath("feature-a/spikes/K004/probe.py")) != "old" {
		t.Error("the code did not go with the spike")
	}
	checkDrafts(t)

	standInEditor(t, replaces(t, "stories/S002.md", "iteration: 2", "iteration: 1"))
	if stdout := mustRun(t, checkout, "edit", "project"); stdout != "Story 2 is now in iteration 1.\n" {
		t.Errorf("xp edit project printed %q", stdout)
	}
}

func TestWhatIsGoneFromTheFolderIsAskedAboutBeforeAnythingIsWritten(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, changeOne(t), removes(t, "stories/S002.md", "spikes/K004/probe.py", "iterations/01.md"), moves(t, "stories/S003.md", "stories/S033.md"))

	// An answer that is neither is asked again.
	printed, status := atATerminal(t, checkout, "\nwhat\nd\n\n", "edit iteration 1")

	checkSeen(t, printed, status, 0, "iterations/01.md was gone, and is back: it is not of a story, a spike or a bug, so it is not deleted here.\n",
		"Gone from the code of spike 4: spikes/K004/probe.py. Delete, or bring back? [d to delete, Enter to bring back] ",
		"stories/S002.md is gone. Delete story 2, as xp delete does, or bring it back? [d to delete, Enter to bring back] ",
		"stories/S003.md has another name, stories/S033.md, and xp gives the names. Give it its name back, or delete story 3 and make a new one from stories/S033.md? [d to delete, Enter to bring back] ",
		"Story 1 changed: title.\nStory 2 is now deleted.\n")
	where := strings.Index(printed, "Nothing is written yet; what you saved is in "+filepath.Join(gittest.Home(), ".local/share/xp/acme/.drafts/feature-a-iteration-1-"))
	if where < 0 || where > strings.Index(printed, "Gone from the code") || strings.Count(printed, "what you saved is in") != 1 {
		t.Errorf("what was seen is\n%s\nwant it to say where the copy is, once, before the first question", printed)
	}
	if strings.Count(printed, "stories/S002.md is gone") != 2 || strings.Contains(printed, "created") {
		t.Errorf("what was seen is\n%s\nwant the second question twice, and nothing created", printed)
	}
	if stdout := mustRun(t, checkout, "show", "--deleted", "2"); !strings.Contains(stdout, "Story two") {
		t.Errorf("xp show --deleted 2 printed %q", stdout)
	}
	if mustRead(t, recordPath("feature-a/spikes/K004/probe.py")) != "old" {
		t.Error("the code is not as it was")
	}
	checkDrafts(t)
}

func TestWhatIsGoneMayBeDeletedWithItsFileRenamedToANewItemOrWithTheCodeOfASpike(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, removes(t, "spikes/K004/probe.py"), moves(t, "stories/S003.md", "stories/S033.md"))

	printed, status := atATerminal(t, checkout, "d\nd\n", "edit iteration 1")

	checkSeen(t, printed, status, 0, "Spike 4 changed: code.\n", "Story 3 is now deleted.\n", "Story 33 was created in iteration 1, from stories/S033.md.\n")
	if _, err := os.Stat(recordPath("feature-a/spikes/K004/probe.py")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the code of the spike: %v, want none", err)
	}
}

func TestWithNoTerminalWhatIsGoneIsRefusedAndTheCopyIsKept(t *testing.T) {
	checkout := projectToEdit(t)
	for _, gone := range []edit{removes(t, "stories/S002.md"), moves(t, "stories/S002.md", "stories/S022.md")} {
		standInEditor(t, changeOne(t), gone)

		stdout, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

		want := "xp edit: these files are gone or have another name, and there is no terminal to ask whether to delete or to bring back: stories/S002.md" + keptIn
		if stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
			t.Errorf("xp edit iteration: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
		}
		if text := mustRead(t, filepath.Join(keptCopy(t, stderr), "stories/S001.md")); !strings.Contains(text, "\n# Edited\n") {
			t.Errorf("the copy has\n%s\nwant what was saved", text)
		}
	}
	if stdout := mustRun(t, checkout, "show", "1"); !strings.HasPrefix(stdout, "# Story 1: Story one\n") {
		t.Errorf("xp show printed %q, want it as it was", stdout)
	}
}

func TestInAFolderEachFileOpensAgainWithItsOwnReasonUntilAllAreCorrected(t *testing.T) {
	checkout := projectToEdit(t)
	opened := t.TempDir()
	editorOfManyOpenings(t,
		each(replaces(t, "stories/S001.md", "points: 2", "points: 4"), replaces(t, "stories/S002.md", "Story two", "Edited"), removes(t, "stories/S003.md"), writes(t, "stories/S010.md", "# A story\n"),
			adds(t, "stories/S002.md", "# xp: mine\n")),
		// One is corrected, and the other is moved with its reason and left broken.
		each(copiesTo(t, "", filepath.Join(opened, "second")), replaces(t, "stories/S001.md", "points: 4", "points: 5"), moves(t, "stories/S010.md", "stories/new.md"),
			rewrites(t, "stories/new.md", func(text string) string {
				return strings.Replace(text, "# A story\n", "", 1) + strings.Replace(newStory, "# Story new\n", "", 1)
			})),
		each(copiesTo(t, "", filepath.Join(opened, "third")), rewrites(t, "stories/new.md", func(text string) string { return strings.Replace(text, "---\n---\n", "---\n---\n# Corrected\n", 1) })))

	printed, status := atATerminal(t, checkout, "d\n", "edit iteration 1")

	checkSeen(t, printed, status, 0, "Iteration 1 was not written. What to correct is at the top of: stories/S001.md, stories/S010.md\n", "What to correct is at the top of: stories/new.md\n",
		"Story 1 changed: points.\nStory 2 changed: title, text.\nStory 3 is now deleted.\nStory 5 was created in iteration 1, from stories/new.md.\n")
	const above = "# xp: iteration 1 was not written. Correct this and save, or close it as it is to leave, with your text kept. These lines are taken out.\n# xp: "
	for file, reason := range map[string]string{
		"second/stories/S001.md": "line 6: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21\n---\n",
		"second/stories/S010.md": "line 3: the file must start with a line ---, followed by its fields and by another line ---\n# A story\n",
		"third/stories/new.md":   "the story has no title; write it in the first line below the fields, after a # and a space, such as # A title\n---\n",
	} {
		if text := mustRead(t, filepath.Join(opened, file)); !strings.HasPrefix(text, above+reason) {
			t.Errorf("%s showed\n%s\nwant it to start with\n%s", file, text, above+reason)
		}
	}
	for file, marks := range map[string]int{"S001.md": 0, "S002.md": 1, "S005.md": 0} {
		if text := mustRead(t, recordPath("feature-a/stories/"+file)); strings.Count(text, "# xp: ") != marks {
			t.Errorf("%s is\n%s\nwant no line of a reason", file, text)
		}
	}
	checkDrafts(t)
}

func TestAFolderLeftAsItIsAfterARefusalIsKeptWithoutTheReasons(t *testing.T) {
	checkout := projectToEdit(t)
	before := mustRead(t, recordPath("feature-a/stories/S001.md"))
	editorOfManyOpenings(t, replaces(t, "stories/S001.md", "points: 2", "points: 4"), endsWith(0))

	printed, status := atATerminal(t, checkout, "\n", "edit iteration 1")

	checkSeen(t, printed, status, 1, "xp edit: stories/S001.md:4: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21"+keptIn)
	if text, want := mustRead(t, filepath.Join(keptCopy(t, printed), "stories/S001.md")), strings.Replace(before, "points: 2", "points: 4", 1); text != want {
		t.Errorf("the copy has\n%s\nwant\n%s", text, want)
	}
}

func TestWhatAnotherProcessWroteWhileTheFolderWasOpenIsNamedAndTheCopyIsKept(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, changeOne(t), replaces(t, "stories/S002.md", "Story two", "Mine"), runsXP("edit", "--title", "Theirs", "1"), runsXP("edit", "--title", "Not touched", "3"))

	stdout, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

	want := "xp edit: what you changed was also changed elsewhere since the folder was opened, and nothing was written over it:\n" + recordPath("feature-a/stories/S001.md") + keptIn
	if stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
		t.Errorf("xp edit iteration: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
	}
	if text := mustRead(t, filepath.Join(keptCopy(t, stderr), "stories/S001.md")); !strings.Contains(text, "\n# Edited\n") {
		t.Errorf("the copy has\n%s\nwant what was saved", text)
	}
	if strings.Contains(mustRead(t, recordPath("feature-a/stories/S002.md")), "Mine") {
		t.Error("another file was written")
	}
}

func TestAnEditorThatReturnsAtOnceWithAFolderMakesXPWaitForEnter(t *testing.T) {
	checkout := projectToEdit(t)
	saved := filepath.Join(t.TempDir(), "saved")
	standInEditor(t, writes(t, "stories/.S001.md.swp", ""), afterItReturned(500*time.Millisecond, removes(t, "stories/.S001.md.swp"), changeOne(t),
		func(*standin.Call) int { return did(t, appendTo(saved, "")) }))

	printed, status := atATerminalWith(t, checkout, &enterOnceThere{path: saved}, "edit iteration 1")

	checkSeen(t, printed, status, 0, "The editor returned at once, with nothing changed.", "Story 1 changed: title.\n")
	checkDrafts(t)
}

func TestAFolderSavedAsItWasOrTakenOutWritesNothing(t *testing.T) {
	checkout := projectToEdit(t)
	for name, test := range map[string]struct {
		edit edit
		want [2]string
	}{
		"saved as it was":                 {endsWith(0), [2]string{"Nothing changed in iteration 1; nothing was written.\n", ""}},
		"taken out":                       {removes(t, ""), [2]string{"", "xp edit: the folder was gone when the editor closed\nNothing was written\n"}},
		"with a copy made and taken away": {each(writes(t, "stories/S001.md~", ""), removes(t, "stories/S001.md~")), [2]string{"Nothing changed in iteration 1; nothing was written.\n", ""}},
	} {
		want := test.want
		standInEditor(t, test.edit)
		if stdout, stderr, _ := runXP(t, checkout, "edit", "iteration", "1"); stdout != want[0] || stderr != want[1] {
			t.Errorf("a folder %s: xp edit iteration printed %q, error output %q; want %q and %q", name, stdout, stderr, want[0], want[1])
		}
		checkDrafts(t)
	}
}

func TestAScriptIsExecutableInTheCopyAndAfterItIsWritten(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		checkout := projectToEdit(t)
		records := filepath.Join(gittest.Home(), ".local/share/xp/acme")
		script := recordPath("feature-a/spikes/K004/run.sh")
		mustWrite(t, script, "echo run\n")
		makeExecutable(t, records, "projects/feature-a/spikes/K004/run.sh")
		standInEditor(t, func(call *standin.Call) int {
			run := openedBy(call, "spikes/K004/run.sh")
			info, err := os.Stat(run)
			if err != nil || !system.Windows() && info.Mode()&0o100 == 0 {
				return 3
			}
			content, err := os.ReadFile(run)
			edited := append(content, "echo edited\n"...)
			return did(t, errors.Join(err, os.WriteFile(run, edited, 0o600), os.WriteFile(openedBy(call, "spikes/K004/new.sh"), edited, info.Mode().Perm())))
		})

		if stdout := mustRun(t, checkout, "edit", "iteration", "1"); stdout != "Spike 4 changed: code.\n" {
			t.Errorf("xp edit iteration printed %q", stdout)
		}

		// Windows keeps no mode in the copy, so a new file there is as any other.
		for name, want := range map[string]bool{"run.sh": true, "new.sh": !system.Windows()} {
			checkExecutable(t, records, "projects/feature-a/spikes/K004/"+name, want)
		}
		standInEditor(t, rewrites(t, "spikes/K004/README.md", func(text string) string { return strings.Replace(text, "iteration: 1\n", "", 1) }))
		if stdout := mustRun(t, checkout, "edit", "project"); stdout != "Spike 4 is now in the backlog.\n" {
			t.Errorf("xp edit project printed %q", stdout)
		}
		checkExecutable(t, records, "projects/feature-a/spikes/K004/run.sh", true)
		if status := gittest.Git(t, records, "status", "--porcelain"); status != "" {
			t.Errorf("git status = %q, want nothing changed by hand", status)
		}
	})
}

// makeExecutable does it as a person does it on Windows too, where only git keeps it: with a commit of their own.
func makeExecutable(t *testing.T, records, file string) {
	t.Helper()
	if !system.Windows() {
		if err := os.Chmod(filepath.Join(records, file), 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	gittest.Git(t, records, "config", "core.fileMode", "false")
	gittest.Git(t, records, "add", "--chmod=+x", file)
	gittest.Git(t, records, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "executable by hand")
}

// checkExecutable looks at what git has of the file, and where the folder keeps it, at the file.
func checkExecutable(t *testing.T, records, file string, want bool) {
	t.Helper()
	info, err := os.Stat(filepath.Join(records, file))
	if err != nil {
		t.Fatal(err)
	}
	inGit := gittest.Git(t, records, "ls-tree", "--format=%(objectmode)", "HEAD", file)
	if !system.Windows() && (info.Mode()&0o100 != 0) != want || (inGit == "100755\n") != want {
		t.Errorf("%s is %v, and %s in git, want it executable: %v", file, info.Mode(), inGit, want)
	}
}

func TestWhatGitIgnoresIsNotInTheCopyAndWhatAppearsThereIsLeftOutAndKept(t *testing.T) {
	for _, command := range []string{"iteration 1", "project"} {
		t.Run(command, func(t *testing.T) {
			checkout := projectToEdit(t)
			mustWrite(t, recordPath("feature-a/spikes/K004/.gitignore"), ".env\n__pycache__/\n")
			mustWrite(t, recordPath("feature-a/spikes/K004/.env"), "SECRET")
			const code = "spikes/K004/"
			standInEditor(t, func(call *standin.Call) int {
				entries, err := os.ReadDir(openedBy(call, code))
				names := ""
				for _, entry := range entries {
					names += entry.Name() + "\n"
				}
				return did(t, errors.Join(err, os.WriteFile(filepath.Join(gittest.Home(), "opened"), []byte(names), 0o600)))
			}, writes(t, code+"probe.py", "new"), writes(t, code+".env", "SECRET 2"), func(call *standin.Call) int {
				return did(t, os.Mkdir(openedBy(call, code+"__pycache__"), 0o700))
			}, writes(t, code+"__pycache__/x.pyc", "SECRET"))

			stdout, stderr, status := runBuiltXP(t, checkout, append([]string{"edit"}, strings.Fields(command)...)...)

			if stdout != "Spike 4 changed: code.\n" || status != 0 {
				t.Errorf("xp edit %s printed %q, error output %q, exit status %d", command, stdout, stderr, status)
			}
			const left = code + ".env, " + code + "__pycache__/x.pyc\n"
			_, kept, found := strings.Cut(strings.TrimSuffix(stderr, ": "+left), "and kept in ")
			if !found || !strings.HasSuffix(stderr, left) || mustRead(t, filepath.Join(kept, code, ".env")) != "SECRET 2" {
				t.Errorf("xp edit %s said %q, want where %q is kept", command, stderr, left)
			}
			if opened := mustRead(t, filepath.Join(gittest.Home(), "opened")); opened != ".gitignore\nREADME.md\nprobe.py\n" {
				t.Errorf("the copy had\n%s\nwant nothing that git ignores", opened)
			}
			if mustRead(t, recordPath("feature-a/spikes/K004/.env")) != "SECRET" {
				t.Error("what git ignores is not as it was in its place")
			}
			mustRun(t, checkout, "edit", "--tags", "after", "4")
			if log := gittest.Git(t, recordPath(""), "log", "--all", "--text", "-SSECRET", "--format=%s"); log != "" {
				t.Errorf("the history has what git ignores, in: %s", log)
			}
		})
	}
}

func TestAHiddenCopyOfAFileIsNotTheFile(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, func(call *standin.Call) int {
		return copiesTo(t, "stories/S001.md", openedBy(call, "stories/.S001.md"))(call)
	})

	if stdout, _, _ := runXP(t, checkout, "edit", "iteration", "1"); stdout != "Nothing changed in iteration 1; nothing was written.\n" {
		t.Errorf("xp edit iteration printed %q", stdout)
	}
}

func TestAFolderOfCodeDoesNotComeBackOverTheFileThatTookItsPlace(t *testing.T) {
	checkout := projectToEdit(t)
	mustWrite(t, recordPath("feature-a/spikes/K004/lib/a.py"), "a")
	standInEditor(t, removes(t, "spikes/K004/lib"), writes(t, "spikes/K004/lib", "mine"))

	printed, status := atATerminal(t, checkout, "\n", "edit iteration 1")

	checkSeen(t, printed, status, 1, filepath.FromSlash("/K004/lib")+" is not a folder, and what is brought back goes in one; give it another name"+keptIn)
	if kept := mustRead(t, filepath.Join(keptCopy(t, printed), "spikes/K004/lib")); kept != "mine" {
		t.Errorf("the file in the copy is %q", kept)
	}

	if printed, status = atATerminal(t, checkout, "d\n", "edit iteration 1"); status != 0 || mustRead(t, recordPath("feature-a/spikes/K004/lib")) != "mine" {
		t.Errorf("what was seen is\n%s\nexit status %d, want the file in the place of the folder", printed, status)
	}
}

func TestNothingIsWrittenNorDeletedThroughALinkInTheCopy(t *testing.T) {
	// The home, and so what the links go to, is another in each case.
	inMine := func(t *testing.T, name, file string) edit {
		return func(call *standin.Call) int {
			return linksTo(t, name, filepath.Join(gittest.Home(), "mine", file))(call)
		}
	}
	file := func(t *testing.T) edit { return inMine(t, "spikes/K004/probe.py", "probe.py") }
	folder := func(t *testing.T) edit {
		return each(removes(t, "spikes/K004/lib"), inMine(t, "spikes/K004/lib", "lib"))
	}
	for name, test := range map[string]struct {
		edit         func(t *testing.T) edit
		answers      string
		status       int
		says, leaves []string
	}{
		"a file, brought back":   {file, "\n", 0, []string{"Nothing changed"}, nil},
		"a file, deleted":        {file, "d\n", 0, []string{"Spike 4 changed: code", "and kept in ", ": spikes/K004/probe.py\n"}, []string{"spikes/K004/probe.py"}},
		"a file, not answered":   {file, "", 1, []string{keptIn}, []string{"spikes/K004/probe.py"}},
		"a folder, brought back": {folder, "\n", 0, []string{"Nothing changed"}, nil},
		"a folder, deleted":      {folder, "d\n", 0, []string{"Spike 4 changed: code", ": spikes/K004/lib\n"}, []string{"spikes/K004/lib"}},
		"a folder inside the copy": {func(t *testing.T) edit {
			return each(moves(t, "spikes/K004/lib", "spikes/K004/other"), linksTo(t, "spikes/K004/lib", "other"))
		}, "\n", 0,
			[]string{"Spike 4 changed: code"}, nil},
		"a new link":             {func(t *testing.T) edit { return inMine(t, "mine", "") }, "\n", 0, []string{"Nothing changed", ": mine\n"}, []string{"mine"}},
		"the folder of the copy": {func(t *testing.T) edit { return each(removes(t, ""), inMine(t, "", "")) }, "", 1, []string{"gone when the editor closed"}, nil},
		"a file refused and then": {func(t *testing.T) edit {
			return each(file(t), replaces(t, "stories/S001.md", "points: 2", "points: 4"))
		}, "\n", 1,
			[]string{keptIn}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			checkout := projectToEdit(t)
			mustWrite(t, recordPath("feature-a/spikes/K004/lib/a.py"), "a")
			mine := filepath.Join(gittest.Home(), "mine")
			mustWrite(t, filepath.Join(mine, "lib/a.py"), "a")
			mustWrite(t, filepath.Join(mine, "probe.py"), "mine")
			mustWrite(t, filepath.Join(mine, "S001.md"), "mine")
			standInEditor(t, notesIn(t, filepath.Join(gittest.Home(), "opened")), test.edit(t))

			printed, status := atATerminal(t, checkout, test.answers, "edit iteration 1")

			checkSeen(t, printed, status, test.status, test.says...)
			for file, want := range map[string]string{"lib/a.py": "a", "probe.py": "mine", "S001.md": "mine"} {
				if content := mustRead(t, filepath.Join(mine, file)); content != want {
					t.Errorf("%s outside the copy is %q, want %q", file, content, want)
				}
			}
			for _, file := range test.leaves {
				path := filepath.Join(mustRead(t, filepath.Join(gittest.Home(), "opened")), file)
				if info, err := os.Lstat(path); err != nil || info.Mode()&fs.ModeSymlink == 0 {
					t.Errorf("%s in the copy: %v (%v), want the link", file, info, err)
				}
			}
		})
	}
}

func TestInAFolderALinkWithoutTheFullCommitWritesNothingAndOneThatWasDoneWithItStopsNoOther(t *testing.T) {
	const result = "\n## Result\n\nhttps://example.com/acme/sample/blob/main/a.go\n"
	checkout := projectToEdit(t)
	done := recordPath("feature-a/stories/S003.md")
	mustWrite(t, done, strings.Replace(mustRead(t, done), "status: pending", "status: done\nclosed_at: 2026-12-01", 1)+result)
	before := mustRead(t, recordPath("feature-a/stories/S001.md"))
	for name, withTheLink := range map[string]edit{
		"stories/S002.md": adds(t, "stories/S002.md", result),
		"stories/new.md":  writes(t, "stories/new.md", newStory+result),
	} {
		standInEditor(t, changeOne(t), withTheLink)

		stdout, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

		if stdout != "" || status != 1 || !strings.Contains(stderr, name+":") || !strings.Contains(stderr, `blob/main/a.go goes to "main"`) || strings.Contains(stderr, "stories/S003.md") {
			t.Errorf("xp edit iteration with the link in %s printed %q, error output %q, exit status %d; want it refused", name, stdout, stderr, status)
		}
		if now := mustRead(t, recordPath("feature-a/stories/S001.md")); now != before {
			t.Errorf("story 1 is\n%s\nwant it as it was", now)
		}
	}

	standInEditor(t, changeOne(t), adds(t, "stories/S003.md", "\n## Notes\n\nSlow.\n"))
	if stdout := mustRun(t, checkout, "edit", "iteration", "1"); stdout != "Story 1 changed: title.\nStory 3 changed: text.\n" {
		t.Errorf("xp edit iteration beside a done story with such a link printed %q", stdout)
	}
}
