package core_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// projectToEdit has two open iterations: in the first, the stories 1 to 3 and the spike 4 with its code; in the
// second, the story 5.
func projectToEdit(t *testing.T) core.Workspace {
	t.Helper()
	workspace := newProject(t)
	for _, title := range []string{"One", "Two", "Three"} {
		createStory(t, workspace, "1", title)
	}
	createSpike(t, workspace, "1", "Probe")
	writeByHand(t, "sample/it01/K004/probe.py", "old")
	writeByHand(t, "sample/it01/K004/lib/a.py", "a")
	createStory(t, workspace, "2", "Five")
	return workspace
}

func readFolder(t *testing.T, workspace core.Workspace, iteration string) (read core.Folder, saved map[string]string) {
	t.Helper()
	read, err := workspace.ReadFolder("", iteration)
	if err != nil {
		t.Fatal(err)
	}
	return read, textsOf(read.Files)
}

func textsOf(files map[string]core.File) map[string]string {
	texts := map[string]string{}
	for name, file := range files {
		texts[name] = file.Text
	}
	return texts
}

func filesOf(texts map[string]string) map[string]core.File {
	files := map[string]core.File{}
	for name, text := range texts {
		files[name] = core.File{Text: text}
	}
	return files
}

func recordsIn(t *testing.T, workspace core.Workspace, read core.Folder, saved map[string]core.File) map[string]core.File {
	t.Helper()
	kept, err := workspace.RecordsIn(read, saved)
	if err != nil {
		t.Fatal(err)
	}
	return kept
}

func changeFolder(t *testing.T, workspace core.Workspace, read core.Folder, saved map[string]string) []string {
	t.Helper()
	edited, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))
	if err != nil {
		t.Fatal(err)
	}
	var done []string
	for _, one := range edited.Records {
		done = append(done, strings.Join(strings.Fields(fmt.Sprintln(one.Type, one.Number, "of", one.Iteration, one.Done, one.Changed, one.From)), " "))
		if _, err := os.Stat(one.Path); err != nil {
			t.Errorf("the path of %+v: %v", one, err)
		}
	}
	return done
}

func checkDone(t *testing.T, done []string, want ...string) {
	t.Helper()
	if !slices.Equal(done, want) {
		t.Errorf("what was done:\n%s\nwant\n%s", strings.Join(done, "\n"), strings.Join(want, "\n"))
	}
}

func take(files map[string]string, from, to string) {
	files[to] = files[from]
	delete(files, from)
}

const newStory = "---\ntitle: New\n---\n\n## Acceptance criteria\n\n- It works.\n"

func TestAFolderIsReadWithTheNamesOfItsRecordsWithoutWhatIsDeletedOrIsNoRecord(t *testing.T) {
	workspace := projectToEdit(t)
	deleteItem(t, workspace, "3")
	writeByHand(t, "sample/it01/notes.md", "mine")
	writeByHand(t, "sample/it01/K004/.git/config", "its own")

	project, _ := readFolder(t, workspace, "")
	iteration, _ := readFolder(t, workspace, "it01")

	inIteration := []string{"K004/README.md", "K004/lib/a.py", "K004/probe.py", "S001.md", "S002.md", "iteration.md"}
	if names := slices.Sorted(maps.Keys(iteration.Files)); !slices.Equal(names, inIteration) || iteration.Files["S001.md"].Text != files(t)[storyFile] {
		t.Errorf("the iteration has %v, want %v as they are", names, inIteration)
	}
	if want := []string{"K004/.git", "notes.md"}; !slices.Equal(iteration.Others, want) {
		t.Errorf("what is no record is %v, want %v", iteration.Others, want)
	}
	var inProject []string
	for _, name := range inIteration {
		inProject = append(inProject, "it01/"+name)
	}
	inProject = append(inProject, "it02/S005.md", "it02/iteration.md", "project.md")
	if names := slices.Sorted(maps.Keys(project.Files)); !slices.Equal(names, inProject) {
		t.Errorf("the project has %v, want %v", names, inProject)
	}
}

func TestAFolderWithARecordToCorrectByHandIsNotOpened(t *testing.T) {
	workspace := projectToEdit(t)
	replaceByHand(t, "sample/it02/S005.md", "title: Five", "title: Five\npoints: 4")

	_, err := workspace.ReadFolder("", "")

	checkRefused(t, "ReadFolder()", err, "a record has to be corrected by hand first", pathOf("sample/it02/S005.md"))
	if _, err := workspace.ReadFolder("", "1"); err != nil {
		t.Errorf("ReadFolder() of another iteration: %v", err)
	}
}

func TestAllThatWasSavedInAFolderIsWrittenInOneCommit(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	before := lastCommits(t, "100")
	for _, file := range []string{"it01/S001.md", "it02/S005.md"} {
		saved[file] = strings.Replace(saved[file], "It works.", "It is edited.", 1)
	}
	saved["it01/iteration.md"] = strings.Replace(saved["it01/iteration.md"], "First", "Edited", 1) + "\nA goal.\n"
	saved["project.md"] += "\nAbout it.\n"
	saved["it01/K004/probe.py"], saved["it01/K004/src/b.py"] = "new", "b"
	take(saved, "it01/S002.md", "it02/S002.md")
	saved["it02/S002.md"] = strings.Replace(saved["it02/S002.md"], "Two", "Two, moved", 1)
	delete(saved, "it01/S003.md")
	saved["it02/new.md"] = newStory

	done := changeFolder(t, workspace, read, saved)

	checkDone(t, done, "iteration 1 of 0 changed title, text", "project 0 of 0 changed text", "spike 4 of 1 changed code", "story 1 of 1 changed text",
		"story 2 of 2 moved title", "story 3 of 1 deleted", "story 5 of 2 changed text", "story 6 of 2 created it02/new.md")
	if log := strings.TrimSuffix(lastCommits(t, "100"), before); log != "sample: 8 records changed together\n" {
		t.Errorf("the new commits are %q, want one", log)
	}
	body := gittest.Git(t, repository(), "log", "-1", "--format=%b")
	if want := "it01: iteration title, text changed\n"; !strings.Contains(body, "it02: S002 moved from it01, title changed\nit01: S003 deleted\nit02: S005 text changed\nit02: S006 created\n") {
		t.Errorf("the message is\n%s\nwant %q and the others", body, want)
	}
	if status := gittest.Git(t, repository(), "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want all committed", status)
	}
	now := files(t)
	if code := now["acme/repo/sample/it01/K004/probe.py"] + now["acme/repo/sample/it01/K004/src/b.py"]; code != "newb" {
		t.Errorf("the code is %q", code)
	}
	moved, created := readItem(t, workspace, "2"), readItem(t, workspace, "6")
	if moved.Title != "Two, moved" || moved.Iteration != 2 || moved.UpdatedAt == moved.CreatedAt {
		t.Errorf("story 2 = %+v", moved)
	}
	if created.Title != "New" || created.Status != "pending" || created.CreatedAt == "" || created.Iteration != 2 || created.AcceptanceCriteria != "- [ ] It works." {
		t.Errorf("story 6 = %+v", created)
	}
}

func TestAFolderSavedAsItWasMakesNoCommit(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "1")
	saved["notes.md"], saved[".S001.md.swp"], saved["K004/lib/a.py~"], saved["K009/x.py"], saved["K004/.git/HEAD"] = "mine", "swap", "backup", "no report", "ref"
	before := lastCommits(t, "1")

	checkDone(t, changeFolder(t, workspace, read, saved))

	if log := lastCommits(t, "1"); log != before {
		t.Errorf("the last commit is %q, want %q", log, before)
	}
	if kept := recordsIn(t, workspace, read, filesOf(saved)); !maps.Equal(kept, read.Files) {
		t.Errorf("RecordsIn() = %v, want what was read", slices.Sorted(maps.Keys(kept)))
	}
}

func TestANewFileTakesTheNumberOfItsNameWhenItIsFreeAndTheNextOneWhenNot(t *testing.T) {
	workspace := projectToEdit(t)
	deleteItem(t, workspace, "3")
	read, saved := readFolder(t, workspace, "1")
	spike := "---\ntitle: New\ntime_box: 1h\n---\n\n## Uncertainties\n\n- Is it?\n"
	for file, content := range map[string]string{"S003.md": newStory, "S005-copy.md": newStory, "S008.md": newStory, "sign-in.md": newStory, "K007.md": spike, "probe/README.md": spike, "probe/a/b.py": "code"} {
		saved[file] = content
	}

	done := changeFolder(t, workspace, read, saved)

	checkDone(t, done, "spike 7 of 1 created K007.md", "story 9 of 1 created S003.md", "story 10 of 1 created S005-copy.md", "story 8 of 1 created S008.md",
		"spike 11 of 1 created probe/README.md", "story 12 of 1 created sign-in.md")
	if now := files(t); now["acme/repo/sample/it01/K011/a/b.py"] != "code" || now["acme/repo/sample/it01/K007/README.md"] == "" {
		t.Errorf("the files are %v, want the new spikes with their code", slices.Sorted(maps.Keys(now)))
	}
}

func TestANewFileDoesNotTakeANumberThatAFileOfTheProjectHasOrAlmostHas(t *testing.T) {
	workspace := projectToEdit(t)
	writeByHand(t, "sample/it01/s010.md", newStory)
	writeByHand(t, "sample/S012.md", newStory)
	read, saved := readFolder(t, workspace, "2")
	for _, file := range []string{"S010-new.md", "S011.md", "S012.md"} {
		saved[file] = newStory
	}

	done := changeFolder(t, workspace, read, saved)

	checkDone(t, done, "story 13 of 2 created S010-new.md", "story 11 of 2 created S011.md", "story 14 of 2 created S012.md")
}

func TestACopyOfAnItemIsANewOne(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	saved["it02/S001.md"] = saved["it01/S001.md"]

	checkDone(t, changeFolder(t, workspace, read, saved), "story 6 of 2 created it02/S001.md")

	if copied := readItem(t, workspace, "6"); copied.Title != "One" || copied.CreatedAt == readItem(t, workspace, "1").CreatedAt {
		t.Errorf("the copy is %+v, want one created now", copied)
	}
}

func TestWhatIsWrongIsToldInEachFileAndNothingIsWritten(t *testing.T) {
	workspace := projectToEdit(t)
	createIteration(t, workspace, "Closed")
	closeIteration(t, workspace, core.IterationClosing{Number: "3"})
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "done", Findings: "Yes."})
	read, saved := readFolder(t, workspace, "")
	before := files(t)
	take(saved, "it01/S001.md", "it02/S001.md")
	saved["it01/S002.md"] = strings.Replace(saved["it01/S002.md"], "title: Two", "title: Edited", 1)
	saved["it01/S003.md"] = strings.Replace(saved["it01/S003.md"], "title: Three\nstatus: pending", "title: Three\nstatus: done\npoints: 4", 1)
	saved["it01/K004/probe.py"] = "new"
	take(saved, "it02/S005.md", "it03/S005.md")
	saved["it03/iteration.md"] = strings.Replace(saved["it03/iteration.md"], "title: Closed", "title: Open", 1)
	saved["it01/iteration.md"] = strings.Replace(saved["it01/iteration.md"], "status: open", "status: closed", 1)
	saved["project.md"] = strings.Replace(saved["project.md"], "repository: ", "repository: other/", 1)
	saved["it02/new.md"] = strings.Replace(newStory, "title: New", "points: 4\nstatus: done", 1)
	saved["it09/new.md"], saved["it04/iteration.md"] = newStory, "---\ntitle: Fourth\n---\n"

	_, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))

	refused, corrects := errors.AsType[core.NotAcceptedIn](err)
	if !corrects {
		t.Fatalf("ChangeFolder() = %v, want what the person can correct", err)
	}
	for file, says := range map[string]string{
		"it02/S001.md":        "story 1 is in progress on laptop",
		"it01/S002.md":        "story 2 is done since ",
		"it01/S003.md":        `line 3: the field "status" is written by xp alone; put back "pending"`,
		"it01/K004/README.md": "never changes again, nor does its code: put back, or take out, it01/K004/probe.py",
		"it03/S005.md":        "iteration 3 is closed since ",
		"it03/iteration.md":   "only its text still changes; put its title back",
		"it01/iteration.md":   `line 3: the field "status" is written by xp alone; put back "open"; "xp close iteration 1" changes it`,
		"project.md":          `line 2: the field "repository" is changed with "xp edit settings" alone`,
		"it02/new.md":         `line 3: a new item is pending, and xp writes the field "status"; take it out` + "\nline 2: the field \"points\" is \"4\"; write 1, 2, 3, 5, 8, 13 or 21\nthe field \"title\" is missing",
		"it09/new.md":         "iteration 9 does not exist",
		"it04/iteration.md":   `an iteration is created with "xp create iteration <title>"; take this file out`,
	} {
		if !strings.Contains(refused[file].Error(), says) {
			t.Errorf("in %s it says %q, want %q", file, refused[file], says)
		}
	}
	if len(refused) != 11 {
		t.Errorf("%d files are refused, want 11:\n%v", len(refused), err)
	}
	checkSameFiles(t, before)
}

func TestWhatChangedElsewhereSinceTheFolderWasReadIsNamedAndNotWrittenOver(t *testing.T) {
	workspace := projectToEdit(t)
	for name, change := range map[string]func(saved map[string]string){
		"sample/it01/S001.md":       func(saved map[string]string) { saved["S001.md"] += "\nMine.\n" },
		"sample/it01/S002.md":       func(saved map[string]string) { delete(saved, "S002.md") },
		"sample/it01/K004/probe.py": func(saved map[string]string) { delete(saved, "K004/probe.py") },
		"sample/it01/K004/new.py":   func(saved map[string]string) { saved["K004/new.py"] = "mine" },
		"sample/it01/iteration.md":  func(saved map[string]string) { saved["iteration.md"] += "\nMine.\n" },
	} {
		read, saved := readFolder(t, workspace, "1")
		writeByHand(t, name, read.Files[strings.TrimPrefix(name, "sample/it01/")].Text+"\nTheirs.\n")
		saved["S003.md"] += "\nAlso mine.\n"
		change(saved)

		_, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))

		checkRefused(t, "ChangeFolder()", err, "was also changed elsewhere since the folder was opened", "\n"+pathOf(name))
		if _, corrects := errors.AsType[core.NotAcceptedIn](err); corrects || strings.Contains(err.Error(), "S003") {
			t.Errorf("%v is told as what the person can correct, or names another file", err)
		}
		if strings.Contains(files(t)["acme/repo/sample/it01/S003.md"], "mine") {
			t.Error("another file was written")
		}
	}

	read, saved := readFolder(t, workspace, "1")
	writeByHand(t, "sample/it01/S001.md", read.Files["S001.md"].Text+"\nTheirs again.\n")
	saved["S002.md"] += "\nMine.\n"
	checkDone(t, changeFolder(t, workspace, read, saved), "story 2 of 1 changed text")
}

func TestWhatIsAddedDoesNotGoToTheRecordThatTookTheNumberOfTheOneThatWasOpen(t *testing.T) {
	h := newHosts(t)
	sync := func(workspace core.Workspace) {
		t.Helper()
		if _, err := workspace.Sync(); err != nil {
			t.Fatal(err)
		}
	}
	create := func(name, title string) core.Workspace {
		workspace := h.on(t, name)
		createIteration(t, workspace, title)
		createSpike(t, workspace, "1", title)
		return workspace
	}
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "One")
	sync(here)
	sync(h.on(t, "there"))
	back := h.away(t)
	create("here", "Mine")
	back()
	sync(create("there", "Theirs"))
	back = h.away(t)
	here = h.on(t, "here")
	read, _ := readFolder(t, here, "")
	back()
	another := h.on(t, "here")
	sync(another)
	told(t, another)
	if now, _ := readFolder(t, here, ""); !strings.Contains(now.Files["it02/iteration.md"].Text, "Theirs") || !strings.Contains(now.Files["it01/K002/README.md"].Text, "Theirs") {
		t.Fatalf("the records of here kept their numbers: %v", now.Files)
	}

	checkChangedElsewhere(t, here, read, map[string]func(saved map[string]string){
		"sample/it01/K002/README.md": func(saved map[string]string) { saved["it01/K002/mine.txt"] = "mine" },
		"sample/it02/iteration.md":   func(saved map[string]string) { saved["it02/new.md"] = newStory },
		"sample/it02/iteration.md ":  func(saved map[string]string) { take(saved, "it01/S001.md", "it02/S001.md") },
	})
}

func TestWhatIsAddedToARecordThatIsGoneMeanwhileIsNotWritten(t *testing.T) {
	workspace := projectToEdit(t)
	read, _ := readFolder(t, workspace, "")
	if _, err := workspace.DeleteItem(core.ItemName{Number: "4"}); err != nil {
		t.Fatal(err)
	}

	checkChangedElsewhere(t, workspace, read, map[string]func(saved map[string]string){
		"sample/it01/K004/README.md": func(saved map[string]string) { saved["it01/K004/mine.txt"] = "mine" },
	})
}

func TestWhatIsAddedGoesToTheSameRecordAlsoWhenSomebodyWorkedInItMeanwhile(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	if _, err := workspace.ChangeText(core.TextChange{Type: "iteration", Number: "1", Append: true, Text: "\nReviewed up to: abc\n"}); err != nil {
		t.Fatal(err)
	}
	if _, err := start(workspace, "4", readItem(t, workspace, "4").Version, false, ""); err != nil {
		t.Fatal(err)
	}
	saved["it01/new.md"], saved["it01/K004/mine.txt"] = newStory, "mine"
	take(saved, "it02/S005.md", "it01/S005.md")

	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 1 changed code", "story 5 of 1 moved", "story 6 of 1 created it01/new.md")

	_, now := readFolder(t, workspace, "")
	if !strings.Contains(now["it01/iteration.md"], "Reviewed up to: abc") || !strings.Contains(now["it01/K004/README.md"], "status: in_progress") || now["it01/K004/mine.txt"] != "mine" {
		t.Errorf("the records are %v, want the work of both", now)
	}
}

func TestAnIterationWithNoDateIsTheSameOnlyWhenNothingInItChanged(t *testing.T) {
	workspace := projectToEdit(t)
	read, _ := readFolder(t, workspace, "")
	created := regexp.MustCompile(`(?m)^created_at: .*\n`)
	writeByHand(t, "sample/it01/iteration.md", created.ReplaceAllString(read.Files["it01/iteration.md"].Text, ""))
	read, saved := readFolder(t, workspace, "")
	saved["it01/new.md"] = newStory
	checkDone(t, changeFolder(t, workspace, read, saved), "story 6 of 1 created it01/new.md")

	writeByHand(t, "sample/it01/iteration.md", read.Files["it01/iteration.md"].Text+"\nTheirs.\n")

	checkChangedElsewhere(t, workspace, read, map[string]func(saved map[string]string){
		"sample/it01/iteration.md": func(saved map[string]string) { saved["it01/new.md"] = newStory },
	})
}

// checkChangedElsewhere takes what each change is refused for by the name of the file, which spaces may follow.
func checkChangedElsewhere(t *testing.T, workspace core.Workspace, read core.Folder, changes map[string]func(saved map[string]string)) {
	t.Helper()
	before := files(t)
	for name, change := range changes {
		saved := textsOf(read.Files)
		change(saved)

		_, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))

		checkRefused(t, "ChangeFolder()", err, "was also changed elsewhere since the folder was opened", pathOf(strings.TrimSpace(name)))
		if err != nil && strings.Count(err.Error(), "\n") != 1 {
			t.Errorf("%v names another file", err)
		}
		if !maps.Equal(files(t), before) {
			t.Error("something was written")
		}
	}
}

func TestWhatIsGoneIsToldAndMayComeBack(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	delete(saved, "it01/iteration.md")
	delete(saved, "it01/S001.md")
	take(saved, "it01/S002.md", "it01/S022.md")
	saved["it01/S022.md"] = strings.Replace(saved["it01/S022.md"], "title: Two", "title: Edited", 1)
	take(saved, "it01/S003.md", "it02/S003.md")
	delete(saved, "it01/K004/probe.py")

	gone := read.Gone(recordsIn(t, workspace, read, filesOf(saved)))

	want := []core.Gone{
		{Files: []string{"it01/iteration.md"}},
		{Files: []string{"it01/K004/probe.py"}, Type: "spike", Number: 4, IsCode: true},
		{Files: []string{"it01/S001.md"}, Type: "story", Number: 1},
		{Files: []string{"it01/S002.md"}, Type: "story", Number: 2, RenamedTo: "it01/S022.md"},
	}
	if !slices.EqualFunc(gone, want, func(a, b core.Gone) bool {
		return slices.Equal(a.Files, b.Files) && a.Type == b.Type && a.Number == b.Number && a.IsCode == b.IsCode && a.RenamedTo == b.RenamedTo
	}) {
		t.Fatalf("Gone() = %+v, want %+v", gone, want)
	}
	for _, one := range gone {
		back, err := read.BroughtBack(one, filesOf(saved))
		if err != nil {
			t.Fatal(err)
		}
		saved = textsOf(back)
	}
	if left := read.Gone(filesOf(saved)); len(left) > 0 || saved["it01/S022.md"] != "" || !strings.Contains(saved["it01/S002.md"], "title: Edited") {
		t.Errorf("after they came back, %+v is gone and the files are %v", left, slices.Sorted(maps.Keys(saved)))
	}
}

func TestASpikeIsMovedRenamedOrGoneWithItsCode(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	for _, name := range []string{"README.md", "probe.py", "lib/a.py"} {
		take(saved, "it01/K004/"+name, "it01/K044/"+name)
	}
	gone := read.Gone(recordsIn(t, workspace, read, filesOf(saved)))
	if len(gone) != 1 || len(gone[0].Files) != 3 || gone[0].RenamedTo != "it01/K044/README.md" {
		t.Fatalf("Gone() = %+v, want the spike alone, with its new name", gone)
	}
	back, err := read.BroughtBack(gone[0], filesOf(saved))
	saved = textsOf(back)
	if err != nil || !maps.Equal(back, read.Files) {
		t.Errorf("the spike came back as %v, %v", saved, err)
	}

	// The person left a part of the code behind, and took another out.
	take(saved, "it01/K004/README.md", "it02/K004/README.md")
	delete(saved, "it01/K004/lib/a.py")
	saved["it02/K004/new.py"] = "new"
	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 2 moved code")

	now := files(t)
	if now["acme/repo/sample/it02/K004/probe.py"] != "old" || now["acme/repo/sample/it02/K004/new.py"] != "new" || now["acme/repo/sample/it02/K004/lib/a.py"] != "" {
		t.Errorf("the files are %v, want the code with the spike", slices.Sorted(maps.Keys(now)))
	}
}

func TestASpikeThatMovedWithTwoVersionsOfAFileOfItsCodeIsRefusedWithBothPaths(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	take(saved, "it01/K004/README.md", "it02/K004/README.md")
	saved["it01/K004/probe.py"], saved["it02/K004/probe.py"] = "edited there", "edited here"
	saved["it02/K004/lib/a.py"] = saved["it01/K004/lib/a.py"]
	before := files(t)

	_, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))

	refused, _ := errors.AsType[core.NotAcceptedIn](err)
	if want := "it01/K004/probe.py and it02/K004/probe.py are the same file of spike 4, which moves whole, and they are not the same; leave only one of them"; refused["it02/K004/README.md"].Error() != want || len(refused) != 1 {
		t.Errorf("ChangeFolder() = %v, want %q", err, want)
	}
	checkSameFiles(t, before)

	delete(saved, "it01/K004/probe.py")
	changeFolder(t, workspace, read, saved)
	if code := files(t)["acme/repo/sample/it02/K004/probe.py"]; code != "edited here" {
		t.Errorf("the code is %q, want the one that was left", code)
	}
}

func TestASpikeDoesNotTakeItsNameBackOverAnotherVersionOfItsCode(t *testing.T) {
	read, saved := readFolder(t, projectToEdit(t), "1")
	take(saved, "K004/README.md", "K044/README.md")
	saved["K044/probe.py"] = "edited"

	_, err := read.BroughtBack(read.Gone(filesOf(saved))[0], filesOf(saved))

	checkRefused(t, "BroughtBack()", err, "K044/probe.py and K004/probe.py are the same file")
}

func TestInTheCodeOfASpikeAFileTakesThePlaceOfAFolderAndAFolderOfAFile(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "1")
	delete(saved, "K004/lib/a.py")
	saved["K004/lib"] = "b"
	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 1 changed code")

	read, saved = readFolder(t, workspace, "1")
	if saved["K004/lib"] != "b" {
		t.Errorf("lib is %q, want the file", saved["K004/lib"])
	}
	delete(saved, "K004/lib")
	saved["K004/lib/deep/a.py"], saved["K004/lib/b.py"] = "a", "b"
	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 1 changed code")

	if _, saved = readFolder(t, workspace, "1"); saved["K004/lib/deep/a.py"] != "a" || saved["K004/lib/b.py"] != "b" {
		t.Errorf("the code is %v, want lib as a folder again", saved)
	}
	if status := gittest.Git(t, repository(), "status", "--porcelain"); status != "" {
		t.Errorf("git status says %q, want nothing", status)
	}
}

func TestADeletedSpikeKeepsItsCodeForWhoRecoversIt(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "1")
	for _, name := range []string{"README.md", "probe.py", "lib/a.py"} {
		delete(saved, "K004/"+name)
	}

	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 1 deleted")

	if code := files(t)["acme/repo/sample/it01/K004/probe.py"]; code != "old" {
		t.Errorf("the code is %q, want it as it was", code)
	}
}

func TestANewSpikeWithItsCodeInTheRepositoryOfTheCodeGetsTheFolderOfTheSetting(t *testing.T) {
	workspace := projectToEdit(t)
	if _, err := workspace.ChangeSettings(core.SettingsChange{Artifact: "spikes", Storage: "repository", Path: "spikes/", Version: readSettings(t, workspace).Version}); err != nil {
		t.Fatal(err)
	}
	read, saved := readFolder(t, workspace, "1")
	saved["probe/README.md"] = "---\ntitle: New\ntime_box: 1h\ncode: b@1a2b3c4\n---\n\n## Uncertainties\n\n- Is it?\n"

	changeFolder(t, workspace, read, saved)

	if code := readItem(t, workspace, "6").Code; code == nil || code.Folder != "spikes/K006" || code.Commit != "1a2b3c4" {
		t.Errorf("the code is in %+v, want it in spikes/K006", code)
	}
}

func TestTheCodeOfASpikeIsAsExecutableAsThePersonSavedIt(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		workspace := projectToEdit(t)
		asOnTheSystem(t)
		for _, name := range []string{"run.sh", "same.sh", "stops.sh"} {
			writeByHand(t, "sample/it01/K004/"+name, "echo run\n")
			makeExecutable(t, "sample/it01/K004/"+name)
		}
		read, _ := readFolder(t, workspace, "")
		saved := maps.Clone(read.Files)
		for _, name := range []string{"README.md", "run.sh", "same.sh", "stops.sh", "probe.py", "lib/a.py"} {
			saved["it02/K004/"+name] = saved["it01/K004/"+name]
			delete(saved, "it01/K004/"+name)
		}
		saved["it02/K004/run.sh"] = core.File{Text: "echo run\necho edited\n", Executable: true}
		saved["it02/K004/stops.sh"] = core.File{Text: "echo run\n"}
		saved["it02/K004/probe.py"] = core.File{Text: "old", Executable: true}
		saved["it02/K004/bin/new.sh"] = core.File{Text: "new", Executable: true}
		saved["it01/probe/README.md"] = core.File{Text: "---\ntitle: New\ntime_box: 1h\n---\n\n## Uncertainties\n\n- Is it?\n"}
		saved["it01/probe/new.sh"] = core.File{Text: "new", Executable: true}

		if _, err := workspace.ChangeFolder(read, recordsIn(t, workspace, read, saved)); err != nil {
			t.Fatal(err)
		}

		for name, want := range map[string]bool{"it02/K004/run.sh": true, "it02/K004/same.sh": true, "it02/K004/stops.sh": false, "it02/K004/probe.py": true,
			"it02/K004/bin/new.sh": true, "it01/K006/new.sh": true, "it02/K004/lib/a.py": false, "it02/K004/README.md": false} {
			checkExecutable(t, "sample/"+name, want)
		}

	})
}

// projectWithSecrets has, beside the code of the spike 4, what three rules make git ignore, and a file that git has
// against one of them.
func projectWithSecrets(t *testing.T) core.Workspace {
	t.Helper()
	workspace := projectToEdit(t)
	gittest.WriteFile(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "git", "ignore"), "of-the-person.token\n")
	writeByHand(t, "sample/.gitignore", "above.token\n")
	writeByHand(t, "sample/it01/K004/.gitignore", ".secret\ngenerated/\n*.kept\n")
	writeByHand(t, "sample/it01/K004/a.kept", "kept")
	gittest.Git(t, repository(), "add", "--force", "acme/repo/sample/it01/K004/a.kept")
	for _, secret := range secrets {
		writeByHand(t, "sample/it01/K004/"+secret, "SECRET")
	}
	createStory(t, workspace, "2", "Six")
	return workspace
}

var secrets = []string{".secret", "lib/generated/a.pyc", "above.token", "of-the-person.token"}

// checkSecrets looks also at what another write commits.
func checkSecrets(t *testing.T, workspace core.Workspace, folder string) {
	t.Helper()
	createStory(t, workspace, "2", "After")
	now := files(t)
	for _, secret := range secrets {
		if now["acme/repo/sample/"+folder+"/"+secret] != "SECRET" {
			t.Errorf("%s is not in %s as it was", secret, folder)
		}
	}
	if log := gittest.Git(t, repository(), "log", "--all", "-m", "--text", "-SSECRET", "--name-only", "--format=%s"); log != "" {
		t.Errorf("the history has what git ignores:\n%s", log)
	}
}

func TestWhatGitIgnoresIsNotInTheFolderThatIsReadAndStaysInItsPlace(t *testing.T) {
	workspace := projectWithSecrets(t)
	read, saved := readFolder(t, workspace, "1")

	want := []string{"K004/.gitignore", "K004/README.md", "K004/a.kept", "K004/lib/a.py", "K004/probe.py", "S001.md", "S002.md", "S003.md", "iteration.md"}
	if names := slices.Sorted(maps.Keys(read.Files)); !slices.Equal(names, want) {
		t.Errorf("the folder has %v, want %v", names, want)
	}
	saved["K004/probe.py"], saved["K004/a.kept"] = "new", "changed"
	for _, secret := range secrets {
		saved["K004/"+secret] = "SECRET of the copy"
	}
	saved["K004/new/.secret"], saved["K004/new/b.py"] = "SECRET of the copy", "b"

	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 1 changed code")

	checkSecrets(t, workspace, "it01/K004")
	if now := files(t); now["acme/repo/sample/it01/K004/new/b.py"] != "b" || now["acme/repo/sample/it01/K004/a.kept"] != "changed" || now["acme/repo/sample/it01/K004/new/.secret"] != "" {
		t.Errorf("the files are %v, want the code that git does not ignore", slices.Sorted(maps.Keys(now)))
	}
}

func TestARuleSavedWithTheFolderIgnoresWhatIsSavedWithIt(t *testing.T) {
	workspace := projectToEdit(t)
	read, saved := readFolder(t, workspace, "")
	saved["it01/K004/.gitignore"], saved["it01/K004/lib/.secret"] = ".secret\n", "SECRET"
	saved["it02/probe/README.md"] = "---\ntitle: New\ntime_box: 1h\n---\n\n## Uncertainties\n\n- Is it?\n"
	saved["it02/probe/.gitignore"], saved["it02/probe/.secret"], saved["it02/probe/b.py"] = ".secret\n", "SECRET", "b"

	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 1 changed code", "spike 6 of 2 created it02/probe/README.md")

	if log := gittest.Git(t, repository(), "log", "--all", "-m", "-SSECRET", "--format=%s"); log != "" {
		t.Errorf("the history has what the new rules ignore: %s", log)
	}
	if now := files(t); now["acme/repo/sample/it02/K006/b.py"] != "b" || now["acme/repo/sample/it02/K006/.gitignore"] == "" {
		t.Errorf("the files are %v, want the rest of the new spike", slices.Sorted(maps.Keys(now)))
	}

	read, saved = readFolder(t, workspace, "")
	saved["it01/K004/.gitignore"], saved["it01/K004/.secret"] = "*.log\n", "SECRET"
	if kept := recordsIn(t, workspace, read, filesOf(saved)); kept["it01/K004/.secret"].Text != "" || kept["it01/K004/.gitignore"].Text != "*.log\n" {
		t.Error("what the rule that is being taken out ignores is taken")
	}
}

func TestWhatGitIgnoresGoesAlongWithASpikeThatIsSavedInAnotherIteration(t *testing.T) {
	workspace := projectWithSecrets(t)
	read, saved := readFolder(t, workspace, "")
	for _, name := range []string{"README.md", ".gitignore", "a.kept", "probe.py", "lib/a.py"} {
		take(saved, "it01/K004/"+name, "it02/K004/"+name)
	}
	saved["it02/K004/new/.secret"] = "SECRET of the copy"

	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 2 moved")

	checkSecrets(t, workspace, "it02/K004")
	if now := files(t); now["acme/repo/sample/it02/K004/a.kept"] != "kept" || now["acme/repo/sample/it02/K004/new/.secret"] != "" {
		t.Errorf("the files are %v, want what git has and no more", slices.Sorted(maps.Keys(now)))
	}
	for file := range files(t) {
		if strings.Contains(file, "it01/K004") {
			t.Errorf("%s was left behind", file)
		}
	}
}

func TestASpikeThatTakesItsNameBackStillHasWhatGitIgnores(t *testing.T) {
	workspace := projectWithSecrets(t)
	read, saved := readFolder(t, workspace, "1")
	for _, name := range []string{"README.md", ".gitignore", "a.kept", "probe.py", "lib/a.py"} {
		take(saved, "K004/"+name, "K044/"+name)
	}
	saved["K044/.secret"] = "SECRET of the copy"
	saved["K044/a.kept"] = "changed"

	kept := recordsIn(t, workspace, read, filesOf(saved))
	gone := read.Gone(kept)
	if len(gone) != 1 {
		t.Fatalf("Gone() = %+v, want the spike", gone)
	}
	back, err := read.BroughtBack(gone[0], kept)
	if err != nil {
		t.Fatal(err)
	}
	checkDone(t, changeFolder(t, workspace, read, textsOf(back)), "spike 4 of 1 changed code")

	checkSecrets(t, workspace, "it01/K004")
	if now := files(t); now["acme/repo/sample/it01/K004/a.kept"] != "changed" {
		t.Error("what git has against the rule lost its change")
	}
}

func TestWhatGitIgnoresStaysWithASpikeThatIsMovedDeletedAndRecovered(t *testing.T) {
	workspace := projectWithSecrets(t)
	if _, err := workspace.MoveItem(core.ItemMove{Number: "4", Version: readItem(t, workspace, "4").Version, Iteration: "2"}); err != nil {
		t.Fatal(err)
	}
	checkSecrets(t, workspace, "it02/K004")
	read, saved := readFolder(t, workspace, "2")
	for file := range saved {
		if strings.HasPrefix(file, "K004/") {
			delete(saved, file)
		}
	}

	checkDone(t, changeFolder(t, workspace, read, saved), "spike 4 of 2 deleted")

	checkSecrets(t, workspace, "it02/K004")
	if _, err := workspace.RecoverItem(core.ItemRecovery{Number: "4", Status: "pending"}); err != nil {
		t.Fatal(err)
	}
	checkSecrets(t, workspace, "it02/K004")
}
