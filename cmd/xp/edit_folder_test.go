package main_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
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
	mustWrite(t, recordPath("feature-a/it01/K004/probe.py"), "old")
	mustRun(t, checkout, "edit", "--theme", "CLI", "4")
	return checkout
}

const (
	newStory  = `printf -- '---\ntitle: Story new\n---\n\n## Acceptance criteria\n\n- [x] It works.\n'`
	keptIn    = "\nNothing was written; your text is kept in "
	changeOne = `sed -i 's/Story one/Edited/' "$1/S001.md"; `
)

func countCommits(t *testing.T) int {
	t.Helper()
	return strings.Count(gittest.Git(t, filepath.Join(os.Getenv("HOME"), ".local/share/xp"), "log", "--format=%H"), "\n")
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
	mustWrite(t, recordPath("feature-a/it01/notes.md"), "mine")
	opened := filepath.Join(t.TempDir(), "opened")
	standInEditor(t, `printf '%s' "$1" > `+opened+`; printf ' ' >> `+opened+`; find "$1" -type f -printf '%P\n' | LC_ALL=C sort | tr '\n' ' ' >> `+opened+`; `+changeOne+
		`sed -i 's/works/is fast/' "$1/S002.md"; printf new > "$1/K004/probe.py"; `+newStory+` > "$1/new.md"; echo mine > "$1/mine.txt"; touch "$1/K004/.probe.py.swp"`)
	before := countCommits(t)

	stdout, stderr, status := runBuiltXP(t, checkout, "edit", "--project", "feature-a", "iteration", "1")

	if want := "Spike 4 changed: code.\nStory 1 changed: title.\nStory 2 changed: text.\nStory 5 was created in iteration 1, from new.md.\n"; stdout != want || status != 0 {
		t.Errorf("xp edit iteration printed %q, exit status %d, want %q and 0", stdout, status, want)
	}
	folder, files, _ := strings.Cut(mustRead(t, opened), " ")
	if name := `/\.drafts/feature-a-iteration-1-\d{8}-\d{6}-\d+$`; !regexp.MustCompile(name).MatchString(folder) || files != "K004/README.md K004/probe.py S001.md S002.md S003.md iteration.md " {
		t.Errorf("the editor opened %s with %s, want %s with the records of the iteration", folder, files, name)
	}
	if want := "Warning: not in the copy, because they are not records: notes.md\n" +
		"Warning: left out, because they are not records or git ignores them, and kept in " + folder + ": K004/.probe.py.swp, mine.txt\n"; stderr != want {
		t.Errorf("xp edit iteration said %q, want %q", stderr, want)
	}
	checkDrafts(t, folder)
	if left, err := os.ReadDir(folder); err != nil || len(left) != 2 {
		t.Errorf("the copy has %v (%v), want only what was left out", left, err)
	}
	if after := countCommits(t); after != before+1 || mustRead(t, recordPath("feature-a/it01/K004/probe.py")) != "new" {
		t.Errorf("%d commits, want %d with the code", after, before+1)
	}
}

func TestWithATitleTheIterationIsRenamedInOneCommitWithNoEditor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	standInEditor(t, "exit 1")
	before := countCommits(t)

	renamed, stderr, status := runXP(t, checkout, "edit", "iteration", "--title", "Sign up", "1")

	if want := "Iteration 1 is now titled \"Sign up\".\n"; renamed != want || stderr != "" || status != 0 {
		t.Errorf("xp edit iteration --title printed %q, error output %q, exit status %d; want %q, nothing and 0", renamed, stderr, status, want)
	}
	if after := countCommits(t); after != before+1 || !strings.Contains(mustRead(t, recordPath("feature-a/it01/iteration.md")), "title: Sign up\n") {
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

func TestInTheFolderOfAProjectAFileInAnotherIterationIsTheItemMoved(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, `mv "$1/it01/S002.md" "$1/it01/K004" "$1/it02"; sed -i 's/Story two/Moved/' "$1/it02/S002.md"`)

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
	if story := edited.Records[1]; story.Number != 2 || story.Done != "moved" || story.Iteration != 2 || story.Changed != "title" || story.Path != recordPath("feature-a/it02/S002.md") {
		t.Errorf("the second record is %+v", story)
	}
	if mustRead(t, recordPath("feature-a/it02/K004/probe.py")) != "old" {
		t.Error("the code did not go with the spike")
	}
	checkDrafts(t)

	standInEditor(t, `mv "$1/it02/S002.md" "$1/it01"`)
	if stdout := mustRun(t, checkout, "edit", "project"); stdout != "Story 2 is now in iteration 1.\n" {
		t.Errorf("xp edit project printed %q", stdout)
	}
}

func TestWhatIsGoneFromTheFolderIsAskedAboutBeforeAnythingIsWritten(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, changeOne+`rm "$1/S002.md" "$1/K004/probe.py" "$1/iteration.md"; mv "$1/S003.md" "$1/S033.md"`)

	// An answer that is neither is asked again.
	printed, status := atATerminal(t, checkout, "\nwhat\nd\n\n", "edit iteration 1")

	checkSeen(t, printed, status, 0, "iteration.md was gone, and is back: it is not of a story, a spike or a bug, so it is not deleted here.\n",
		"Gone from the code of spike 4: K004/probe.py. Delete, or bring back? [d to delete, Enter to bring back] ",
		"S002.md is gone. Delete story 2, as xp delete does, or bring it back? [d to delete, Enter to bring back] ",
		"S003.md has another name, S033.md, and xp gives the names. Give it its name back, or delete story 3 and make a new one from S033.md? [d to delete, Enter to bring back] ",
		"Story 1 changed: title.\nStory 2 is now deleted.\n")
	where := strings.Index(printed, "Nothing is written yet; what you saved is in "+filepath.Join(os.Getenv("HOME"), ".local/share/xp/.drafts/feature-a-iteration-1-"))
	if where < 0 || where > strings.Index(printed, "Gone from the code") || strings.Count(printed, "what you saved is in") != 1 {
		t.Errorf("what was seen is\n%s\nwant it to say where the copy is, once, before the first question", printed)
	}
	if strings.Count(printed, "S002.md is gone") != 2 || strings.Contains(printed, "created") {
		t.Errorf("what was seen is\n%s\nwant the second question twice, and nothing created", printed)
	}
	if stdout := mustRun(t, checkout, "show", "--deleted", "2"); !strings.Contains(stdout, "Story two") {
		t.Errorf("xp show --deleted 2 printed %q", stdout)
	}
	if mustRead(t, recordPath("feature-a/it01/K004/probe.py")) != "old" {
		t.Error("the code is not as it was")
	}
	checkDrafts(t)
}

func TestWhatIsGoneMayBeDeletedWithItsFileRenamedToANewItemOrWithTheCodeOfASpike(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, `rm "$1/K004/probe.py"; mv "$1/S003.md" "$1/S033.md"`)

	printed, status := atATerminal(t, checkout, "d\nd\n", "edit iteration 1")

	checkSeen(t, printed, status, 0, "Spike 4 changed: code.\n", "Story 3 is now deleted.\n", "Story 33 was created in iteration 1, from S033.md.\n")
	if _, err := os.Stat(recordPath("feature-a/it01/K004/probe.py")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the code of the spike: %v, want none", err)
	}
}

func TestWithNoTerminalWhatIsGoneIsRefusedAndTheCopyIsKept(t *testing.T) {
	checkout := projectToEdit(t)
	for _, script := range []string{`rm "$1/S002.md"`, `mv "$1/S002.md" "$1/S022.md"`} {
		standInEditor(t, changeOne+script)

		stdout, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

		want := "xp edit: these files are gone or have another name, and there is no terminal to ask whether to delete or to bring back: S002.md" + keptIn
		if stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
			t.Errorf("xp edit iteration: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
		}
		if text := mustRead(t, filepath.Join(keptCopy(t, stderr), "S001.md")); !strings.Contains(text, "title: Edited\n") {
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
		`sed -i 's/points: 2/points: 4/' "$1/S001.md"; sed -i 's/Story two/Edited/' "$1/S002.md"; rm "$1/S003.md"; echo '# A story' > "$1/S010.md"; printf '# xp: mine\n' >> "$1/S002.md"`,
		// One is corrected, and the other is moved with its reason and left broken.
		`cp -r "$1" `+opened+`/second; sed -i 's/points: 4/points: 5/' "$1/S001.md"; mv "$1/S010.md" "$1/new.md"; sed -i "/^# A story/d" "$1/new.md"; `+newStory+` >> "$1/new.md"; sed -i 's/title: .*/title:/' "$1/new.md"`,
		`cp -r "$1" `+opened+`/third; sed -i 's/title:$/title: Corrected/' "$1/new.md"`)

	printed, status := atATerminal(t, checkout, "d\n", "edit iteration 1")

	checkSeen(t, printed, status, 0, "Iteration 1 was not written. What to correct is at the top of: S001.md, S010.md\n", "What to correct is at the top of: new.md\n",
		"Story 1 changed: points.\nStory 2 changed: title, text.\nStory 3 is now deleted.\nStory 5 was created in iteration 1, from new.md.\n")
	const above = "# xp: iteration 1 was not written. Correct this and save, or close it as it is to leave, with your text kept. These lines are taken out.\n# xp: "
	for file, reason := range map[string]string{
		"second/S001.md": "line 6: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21\n---\n",
		"second/S010.md": "line 3: the file must start with a line ---, followed by its fields and by another line ---\n# A story\n",
		"third/new.md":   "line 4: the field \"title\" is empty; write its value\n---\n",
	} {
		if text := mustRead(t, filepath.Join(opened, file)); !strings.HasPrefix(text, above+reason) {
			t.Errorf("%s showed\n%s\nwant it to start with\n%s", file, text, above+reason)
		}
	}
	for file, marks := range map[string]int{"S001.md": 0, "S002.md": 1, "S005.md": 0} {
		if text := mustRead(t, recordPath("feature-a/it01/"+file)); strings.Count(text, "# xp: ") != marks {
			t.Errorf("%s is\n%s\nwant no line of a reason", file, text)
		}
	}
	checkDrafts(t)
}

func TestAFolderLeftAsItIsAfterARefusalIsKeptWithoutTheReasons(t *testing.T) {
	checkout := projectToEdit(t)
	before := mustRead(t, recordPath("feature-a/it01/S001.md"))
	editorOfManyOpenings(t, `sed -i 's/points: 2/points: 4/' "$1/S001.md"`, "true")

	printed, status := atATerminal(t, checkout, "\n", "edit iteration 1")

	checkSeen(t, printed, status, 1, "xp edit: S001.md:4: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21"+keptIn)
	if text, want := mustRead(t, filepath.Join(keptCopy(t, printed), "S001.md")), strings.Replace(before, "points: 2", "points: 4", 1); text != want {
		t.Errorf("the copy has\n%s\nwant\n%s", text, want)
	}
}

func TestWhatAnotherProcessWroteWhileTheFolderWasOpenIsNamedAndTheCopyIsKept(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, changeOne+`sed -i 's/Story two/Mine/' "$1/S002.md"; `+binary+` edit --title Theirs 1 > /dev/null; `+binary+` edit --title 'Not touched' 3 > /dev/null`)

	stdout, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

	want := "xp edit: what you changed was also changed elsewhere since the folder was opened, and nothing was written over it:\n" + recordPath("feature-a/it01/S001.md") + keptIn
	if stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
		t.Errorf("xp edit iteration: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
	}
	if text := mustRead(t, filepath.Join(keptCopy(t, stderr), "S001.md")); !strings.Contains(text, "title: Edited\n") {
		t.Errorf("the copy has\n%s\nwant what was saved", text)
	}
	if strings.Contains(mustRead(t, recordPath("feature-a/it01/S002.md")), "Mine") {
		t.Error("another file was written")
	}
}

func TestAnEditorThatReturnsAtOnceWithAFolderMakesXPWaitForEnter(t *testing.T) {
	checkout := projectToEdit(t)
	saved := filepath.Join(t.TempDir(), "saved")
	standInEditor(t, `touch "$1/.S001.md.swp"; (sleep 0.5; rm "$1/.S001.md.swp"; `+changeOne+`touch `+saved+`) > /dev/null 2>&1 &`)

	printed, status := atATerminalWith(t, checkout, &enterOnceThere{path: saved}, "edit iteration 1")

	checkSeen(t, printed, status, 0, "The editor returned at once, with nothing changed.", "Story 1 changed: title.\n")
	checkDrafts(t)
}

func TestAFolderSavedAsItWasOrTakenOutWritesNothing(t *testing.T) {
	checkout := projectToEdit(t)
	for script, want := range map[string][2]string{
		"true":                            {"Nothing changed in iteration 1; nothing was written.\n", ""},
		`rm -r "$1"`:                      {"", "xp edit: the folder was gone when the editor closed\nNothing was written\n"},
		`touch "$1/S001.md~"; rm "$1"/*~`: {"Nothing changed in iteration 1; nothing was written.\n", ""},
	} {
		standInEditor(t, script)
		if stdout, stderr, _ := runXP(t, checkout, "edit", "iteration", "1"); stdout != want[0] || stderr != want[1] {
			t.Errorf("after %s, xp edit iteration printed %q, error output %q; want %q and %q", script, stdout, stderr, want[0], want[1])
		}
		checkDrafts(t)
	}
}

func TestAScriptIsExecutableInTheCopyAndAfterItIsWritten(t *testing.T) {
	checkout := projectToEdit(t)
	script := recordPath("feature-a/it01/K004/run.sh")
	mustWrite(t, script, "#!/bin/sh\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	standInEditor(t, `test -x "$1/K004/run.sh" || exit 3; echo 'echo edited' >> "$1/K004/run.sh"; cp -p "$1/K004/run.sh" "$1/K004/new.sh"`)

	if stdout := mustRun(t, checkout, "edit", "iteration", "1"); stdout != "Spike 4 changed: code.\n" {
		t.Errorf("xp edit iteration printed %q", stdout)
	}

	for _, name := range []string{"run.sh", "new.sh"} {
		if info, err := os.Stat(recordPath("feature-a/it01/K004/" + name)); err != nil || info.Mode()&0o100 == 0 {
			t.Errorf("%s is %v (%v), want it executable", name, info, err)
		}
	}
}

func TestWhatGitIgnoresIsNotInTheCopyAndWhatAppearsThereIsLeftOutAndKept(t *testing.T) {
	for command, folder := range map[string]string{"iteration 1": "", "project": "it01/"} {
		t.Run(command, func(t *testing.T) {
			checkout := projectToEdit(t)
			mustWrite(t, recordPath("feature-a/it01/K004/.gitignore"), ".env\n__pycache__/\n")
			mustWrite(t, recordPath("feature-a/it01/K004/.env"), "SECRET")
			standInEditor(t, `cd "$1/`+folder+`K004" && ls -A > "$HOME/opened" && printf new > probe.py && printf 'SECRET 2' > .env && mkdir __pycache__ && printf SECRET > __pycache__/x.pyc`)

			stdout, stderr, status := runBuiltXP(t, checkout, append([]string{"edit"}, strings.Fields(command)...)...)

			if stdout != "Spike 4 changed: code.\n" || status != 0 {
				t.Errorf("xp edit %s printed %q, error output %q, exit status %d", command, stdout, stderr, status)
			}
			left := folder + "K004/.env, " + folder + "K004/__pycache__/x.pyc\n"
			_, kept, found := strings.Cut(strings.TrimSuffix(stderr, ": "+left), "and kept in ")
			if !found || !strings.HasSuffix(stderr, left) || mustRead(t, filepath.Join(kept, folder, "K004/.env")) != "SECRET 2" {
				t.Errorf("xp edit %s said %q, want where %q is kept", command, stderr, left)
			}
			if opened := mustRead(t, filepath.Join(os.Getenv("HOME"), "opened")); opened != ".gitignore\nREADME.md\nprobe.py\n" {
				t.Errorf("the copy had\n%s\nwant nothing that git ignores", opened)
			}
			if mustRead(t, recordPath("feature-a/it01/K004/.env")) != "SECRET" {
				t.Error("what git ignores is not as it was in its place")
			}
			mustRun(t, checkout, "edit", "--theme", "After", "4")
			if log := gittest.Git(t, recordPath(""), "log", "--all", "--text", "-SSECRET", "--format=%s"); log != "" {
				t.Errorf("the history has what git ignores, in: %s", log)
			}
		})
	}
}

func TestAHiddenCopyOfAFileIsNotTheFile(t *testing.T) {
	checkout := projectToEdit(t)
	standInEditor(t, `cp "$1/S001.md" "$1/.S001.md"`)

	if stdout, _, _ := runXP(t, checkout, "edit", "iteration", "1"); stdout != "Nothing changed in iteration 1; nothing was written.\n" {
		t.Errorf("xp edit iteration printed %q", stdout)
	}
}

func TestAFolderOfCodeDoesNotComeBackOverTheFileThatTookItsPlace(t *testing.T) {
	checkout := projectToEdit(t)
	mustWrite(t, recordPath("feature-a/it01/K004/lib/a.py"), "a")
	standInEditor(t, `rm -r "$1/K004/lib"; printf mine > "$1/K004/lib"`)

	printed, status := atATerminal(t, checkout, "\n", "edit iteration 1")

	checkSeen(t, printed, status, 1, "/K004/lib is not a folder, and what is brought back goes in one; give it another name"+keptIn)
	if kept := mustRead(t, filepath.Join(keptCopy(t, printed), "K004/lib")); kept != "mine" {
		t.Errorf("the file in the copy is %q", kept)
	}

	if printed, status = atATerminal(t, checkout, "d\n", "edit iteration 1"); status != 0 || mustRead(t, recordPath("feature-a/it01/K004/lib")) != "mine" {
		t.Errorf("what was seen is\n%s\nexit status %d, want the file in the place of the folder", printed, status)
	}
}

func TestNothingIsWrittenNorDeletedThroughALinkInTheCopy(t *testing.T) {
	const gone, linked = `rm -r "$1/K004/lib"; `, `ln -s "$HOME/mine/lib" "$1/K004/lib"; `
	for name, test := range map[string]struct {
		script, answers string
		status          int
		says, leaves    []string
	}{
		"a file, brought back":   {`ln -sf "$HOME/mine/probe.py" "$1/K004/probe.py"`, "\n", 0, []string{"Nothing changed"}, nil},
		"a file, deleted":        {`ln -sf "$HOME/mine/probe.py" "$1/K004/probe.py"`, "d\n", 0, []string{"Spike 4 changed: code", "and kept in ", ": K004/probe.py\n"}, []string{"K004/probe.py"}},
		"a file, not answered":   {`ln -sf "$HOME/mine/probe.py" "$1/K004/probe.py"`, "", 1, []string{keptIn}, []string{"K004/probe.py"}},
		"a folder, brought back": {gone + linked, "\n", 0, []string{"Nothing changed"}, nil},
		"a folder, deleted":      {gone + linked, "d\n", 0, []string{"Spike 4 changed: code", ": K004/lib\n"}, []string{"K004/lib"}},
		"a folder inside the copy": {`mv "$1/K004/lib" "$1/K004/other"; ln -s other "$1/K004/lib"`, "\n", 0,
			[]string{"Spike 4 changed: code"}, nil},
		"a new link":              {`ln -s "$HOME/mine" "$1/mine"`, "\n", 0, []string{"Nothing changed", ": mine\n"}, []string{"mine"}},
		"the folder of the copy":  {`rm -r "$1"; ln -s "$HOME/mine" "$1"`, "", 1, []string{"gone when the editor closed"}, nil},
		"a file refused and then": {`ln -sf "$HOME/mine/probe.py" "$1/K004/probe.py"; sed -i 's/points: 2/points: 4/' "$1/S001.md"`, "\n", 1, []string{keptIn}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			checkout := projectToEdit(t)
			mustWrite(t, recordPath("feature-a/it01/K004/lib/a.py"), "a")
			mine := filepath.Join(os.Getenv("HOME"), "mine")
			mustWrite(t, filepath.Join(mine, "lib/a.py"), "a")
			mustWrite(t, filepath.Join(mine, "probe.py"), "mine")
			mustWrite(t, filepath.Join(mine, "S001.md"), "mine")
			standInEditor(t, `printf '%s' "$1" > "$HOME/opened"; `+test.script)

			printed, status := atATerminal(t, checkout, test.answers, "edit iteration 1")

			checkSeen(t, printed, status, test.status, test.says...)
			for file, want := range map[string]string{"lib/a.py": "a", "probe.py": "mine", "S001.md": "mine"} {
				if content := mustRead(t, filepath.Join(mine, file)); content != want {
					t.Errorf("%s outside the copy is %q, want %q", file, content, want)
				}
			}
			for _, file := range test.leaves {
				path := filepath.Join(mustRead(t, filepath.Join(os.Getenv("HOME"), "opened")), file)
				if info, err := os.Lstat(path); err != nil || info.Mode()&fs.ModeSymlink == 0 {
					t.Errorf("%s in the copy: %v (%v), want the link", file, info, err)
				}
			}
		})
	}
}

func TestInAFolderALinkWithoutTheFullCommitWritesNothingAndOneThatWasDoneWithItStopsNoOther(t *testing.T) {
	const result = `\n## Result\n\nhttps://example.com/acme/sample/blob/main/a.go\n`
	checkout := projectToEdit(t)
	done := recordPath("feature-a/it01/S003.md")
	mustWrite(t, done, strings.Replace(mustRead(t, done), "status: pending", "status: done\nclosed_at: 2026-12-01", 1)+strings.ReplaceAll(result, `\n`, "\n"))
	before := mustRead(t, recordPath("feature-a/it01/S001.md"))
	for name, script := range map[string]string{
		"S002.md": changeOne + `printf '` + result + `' >> "$1/S002.md"`,
		"new.md":  changeOne + `{ ` + newStory + `; printf '` + result + `'; } > "$1/new.md"`,
	} {
		standInEditor(t, script)

		stdout, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

		if stdout != "" || status != 1 || !strings.Contains(stderr, name+":") || !strings.Contains(stderr, `blob/main/a.go goes to "main"`) || strings.Contains(stderr, "S003.md") {
			t.Errorf("xp edit iteration with the link in %s printed %q, error output %q, exit status %d; want it refused", name, stdout, stderr, status)
		}
		if now := mustRead(t, recordPath("feature-a/it01/S001.md")); now != before {
			t.Errorf("story 1 is\n%s\nwant it as it was", now)
		}
	}

	standInEditor(t, changeOne+`printf '\n## Notes\n\nSlow.\n' >> "$1/S003.md"`)
	if stdout := mustRun(t, checkout, "edit", "iteration", "1"); stdout != "Story 1 changed: title.\nStory 3 changed: text.\n" {
		t.Errorf("xp edit iteration beside a done story with such a link printed %q", stdout)
	}
}
