package core_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheFirstWriteOfATextCreatesItsFolderAndFileAndTheNextReplacesItKeepingThePreviousCopy(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	path := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")
	unwritten := readText(t, workspace, core.ItemLabels{Label: "14a"})

	first, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "First.\n", Version: unwritten.Version})
	if err != nil {
		t.Fatalf("ChangeText() of an unwritten text error = %v", err)
	}
	second, err := workspace.ChangeText(core.TextChange{Label: "14a", Type: "story", Text: "Second.\n", Version: first.Version})
	if err != nil {
		t.Fatalf("ChangeText() of a written text error = %v", err)
	}

	want := core.Text{Project: "feature-a", Type: "story", Label: "14a", Path: path, Text: "Second.\n", Version: versionOf("Second.\n")}
	if !reflect.DeepEqual(second, want) || first.Text != "First.\n" || first.Version != versionOf("First.\n") {
		t.Errorf("ChangeText() answered %+v and %+v, want the first text and then %+v", first, second, want)
	}
	if read := readText(t, workspace, core.ItemLabels{Label: "14a"}); !reflect.DeepEqual(read, want) {
		t.Errorf("ReadText() after the writes = %+v, want %+v", read, want)
	}
	assertFiles(t, filepath.Dir(path), map[string]string{"14a.md": "Second.\n", "14a.md.previous": "First.\n"})
}

func readText(t *testing.T, workspace core.Workspace, labels core.ItemLabels) core.Text {
	t.Helper()
	text, err := workspace.ReadText(labels)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func assertFiles(t *testing.T, folder string, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got[entry.Name()] = string(content)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the files in %s are %q, want %q", folder, got, want)
	}
}

func TestATextChangedOrCreatedSinceItWasReadIsNotWrittenAndTheRefusalCarriesItAsItIsNow(t *testing.T) {
	for name, before := range map[string]*string{"changed": ptr("Read.\n"), "created": nil} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			createProject(t, workspace, "feature-a")
			createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
			createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
			path := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")
			if before != nil {
				writeText(t, path, *before)
			}
			read := readText(t, workspace, core.ItemLabels{Label: "14a"})
			writeText(t, path, "Saved in an editor.\n")

			text, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Mine.\n", Version: read.Version})

			current, _ := json.Marshal(core.Text{Project: "feature-a", Type: "story", Label: "14a", Path: path,
				Text: "Saved in an editor.\n", Version: versionOf("Saved in an editor.\n")})
			want := `the text of story "14a" changed since version ` + read.Version + ` was read, and nothing was written; ` +
				"merge your text into the text as it is now, below, and try again with its version:\n" + string(current)
			if err == nil || err.Error() != want || text != (core.Text{}) {
				t.Errorf("ChangeText() = %+v, error %v; want nothing and %q", text, err, want)
			}
			assertFiles(t, filepath.Dir(path), map[string]string{"14a.md": "Saved in an editor.\n"})
		})
	}
}

func ptr(text string) *string { return &text }

func TestAppendingAddsTheTextToTheEndExactlyAsGivenWithoutAVersionCreatingTheFileWhenThereIsNone(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	path := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")

	first, firstErr := workspace.ChangeText(core.TextChange{Label: "14a", Text: "No final newline", Append: true})
	second, secondErr := workspace.ChangeText(core.TextChange{Label: "14a", Text: "\r\nSecond.", Append: true})

	whole := "No final newline\r\nSecond."
	want := core.Text{Project: "feature-a", Type: "story", Label: "14a", Path: path, Text: whole, Version: versionOf(whole)}
	if firstErr != nil || secondErr != nil || first.Text != "No final newline" || !reflect.DeepEqual(second, want) {
		t.Errorf("ChangeText() appending = %+v and %+v, errors %v and %v; want the first text and then %+v",
			first, second, firstErr, secondErr, want)
	}
	assertFiles(t, filepath.Dir(path), map[string]string{"14a.md": whole})
}

func TestATextChangeGivesEitherTheVersionReadOrAppendNeitherBothNorNone(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})

	for _, refused := range []struct {
		change core.TextChange
		want   string
	}{
		{core.TextChange{Label: "14a", Text: "x", Version: versionOf(""), Append: true},
			"give either the version of the text that was read, to replace it, or append, to add to its end, not both"},
		{core.TextChange{Label: "14a", Text: "x"},
			"give the version of the text that was read, to replace it, or append, to add to its end"},
	} {
		text, err := workspace.ChangeText(refused.change)

		if err == nil || err.Error() != refused.want || text != (core.Text{}) {
			t.Errorf("ChangeText(%+v) = %+v, error %v; want nothing and %q", refused.change, text, err, refused.want)
		}
	}
	if read := readText(t, workspace, core.ItemLabels{Label: "14a"}); read.Text != "" {
		t.Errorf("the text after the refusals is %q, want it not written", read.Text)
	}
}

func TestTheTextOfADoneOrDiscardedItemAndOfAClosedIterationIsWrittenAndThatOfADeletedItemIsNot(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "done"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Discarded", Document: criteria()})
	changeStatus(t, workspace, core.StatusChange{Label: "2", Status: "discarded", Reason: "Replaced"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Deleted", Document: criteria()})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Story 2 was replaced"}); err != nil {
		t.Fatal(err)
	}

	for _, labels := range []core.ItemLabels{{Label: "1"}, {Label: "2"}, {Label: "1", Type: "iteration"}} {
		change := core.TextChange{Label: labels.Label, Type: labels.Type, Text: "Lessons.\n", Version: versionOf("")}
		if _, err := workspace.ChangeText(change); err != nil {
			t.Errorf("ChangeText(%+v) error = %v, want it written", change, err)
		}
	}
	for _, change := range []core.TextChange{
		{Label: "3", Text: "Lost.\n", Version: versionOf("")},
		{Label: "3", Text: "Lost.\n", Append: true},
	} {
		text, err := workspace.ChangeText(change)

		want := `"3" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`
		if err == nil || err.Error() != want || text != (core.Text{}) {
			t.Errorf("ChangeText(%+v) = %+v, error %v; want nothing and %q", change, text, err, want)
		}
	}
	assertFiles(t, filepath.Join(textsOf(home, "feature-a"), "1"), map[string]string{"1.md": "Lessons.\n", "2.md": "Lessons.\n"})
}

func TestNoLabelMakesATextBeWrittenOutsideTheFolderOfTheTexts(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "../x", Title: "Odd"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "a/b", Title: "Odd", Document: criteria()})

	for _, change := range []core.TextChange{
		{Label: "../x", Type: "iteration", Text: "Out.\n", Version: versionOf("")},
		{Label: "a/b", Text: "Out.\n", Append: true},
	} {
		text, err := workspace.ChangeText(change)

		want := fmt.Sprintf("the label %q cannot be the name of a file, so no text can be kept for a record with it", change.Label)
		if err == nil || err.Error() != want || text != (core.Text{}) {
			t.Errorf("ChangeText(%+v) = %+v, error %v; want nothing and %q", change, text, err, want)
		}
	}
	if _, err := os.Stat(textsOf(home, "feature-a")); err == nil {
		t.Error("the folder of the texts exists after the refused writes, want nothing written")
	}
}

func TestTheFirstWriteRecordsThePlaceOfTheTextInTheDocumentOfItsRecord(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Replaced", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14b", Title: "Appended", Document: criteria()})

	for _, change := range []core.TextChange{
		{Label: "14a", Text: "First.\n", Version: versionOf("")},
		{Label: "14a", Text: "Second.\n", Version: versionOf("First.\n")},
		{Label: "14b", Text: "Appended.\n", Append: true},
		{Label: "1", Type: "iteration", Text: "Lessons.\n", Version: versionOf("")},
	} {
		if _, err := workspace.ChangeText(change); err != nil {
			t.Fatalf("ChangeText(%+v) error = %v", change, err)
		}
	}

	database := databaseOf(home, "feature-a")
	want := map[string]string{
		"14a": `{"storage":"local","path":"iterations/1/14a.md"}`,
		"14b": `{"storage":"local","path":"iterations/1/14b.md"}`,
		"1":   `{"storage":"local","path":"iterations/1.md"}`,
	}
	for _, record := range append(storedRecords(t, database, "story"), storedRecords(t, database, "iteration")...) {
		var document map[string]json.RawMessage
		if err := json.Unmarshal([]byte(record.Document), &document); err != nil {
			t.Fatal(err)
		}
		if string(document["text_place"]) != want[record.Label] {
			t.Errorf("the document of %s holds the text place %s, want %s", record.Label, document["text_place"], want[record.Label])
		}
	}
}

func TestTheRecordedPlaceOfATextIsWhereItIsReadAndWritten(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	database := databaseOf(home, "feature-a")
	if err := execBypassingTheProduct(t, database, `UPDATE records SET document = json_set(document, '$.text_place',
		json('{"storage":"local","path":"elsewhere/14a.md"}')) WHERE label = '14a'`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(database), "elsewhere", "14a.md")
	writeText(t, path, "Recorded.\n")
	writeText(t, filepath.Join(textsOf(home, "feature-a"), "1", "14a.md"), "Default.\n")

	read := readText(t, workspace, core.ItemLabels{Label: "14a"})
	written, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Written.\n", Version: read.Version})

	if read.Path != path || read.Text != "Recorded.\n" || err != nil || written.Path != path {
		t.Errorf("ReadText() = %+v and ChangeText() = %+v, error %v; want both at %s", read, written, err, path)
	}
	assertFiles(t, filepath.Dir(path), map[string]string{"14a.md": "Written.\n", "14a.md.previous": "Recorded.\n"})
}

func TestThePlaceOfATextIsAnsweredWithTheItemOutOfItsVersionAndWrittenOnlyByTheServer(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Context.\n", Append: true}); err != nil {
		t.Fatal(err)
	}

	changed, err := workspace.ChangeItem(core.ItemChange{Label: "14a", Version: read.Version, Title: "Edited"})

	place := &core.TextPlace{Storage: "local", Path: "iterations/1/14a.md"}
	if err != nil || !reflect.DeepEqual(changed.TextPlace, place) || changed.Document["text_place"] != nil {
		t.Errorf("ChangeItem() with the version read before the text was written = %+v, error %v; want it changed with the text at %+v",
			changed, err, place)
	}
	if again := readItem(t, workspace, "14a"); !reflect.DeepEqual(again.TextPlace, place) {
		t.Errorf("ReadItem() after the change = %+v, want the text at %+v", again, place)
	}
	whole, err := workspace.ReadIteration("", "1")
	if err != nil || len(whole.Items) != 1 || !reflect.DeepEqual(whole.Items[0].TextPlace, place) {
		t.Errorf("ReadIteration() = %+v, error %v; want its item with the text at %+v", whole, err, place)
	}
	want := `the story field "text_place" is written by the server when the story has its text written; leave it out`
	document := map[string]any{"acceptance_criteria": []any{"It works."}, "text_place": map[string]any{"storage": "local", "path": "x.md"}}
	if _, err := workspace.ChangeItem(core.ItemChange{Label: "14a", Version: changed.Version, Document: document}); err == nil || err.Error() != want {
		t.Errorf("ChangeItem() with the field text_place error = %v, want %q", err, want)
	}
	if _, err := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "15", Title: "With text", Document: document}); err == nil || err.Error() != want {
		t.Errorf("CreateStory() with the field text_place error = %v, want %q", err, want)
	}
}

func TestARefusedWriteLeavesThePreviousCopyAsItWas(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	for _, change := range []core.TextChange{
		{Label: "14a", Text: "First.\n", Version: versionOf("")},
		{Label: "14a", Text: "Second.\n", Version: versionOf("First.\n")},
	} {
		if _, err := workspace.ChangeText(change); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")
	writeText(t, path, "Saved in an editor.\n")

	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Mine.\n", Version: versionOf("Second.\n")}); err == nil {
		t.Fatal("ChangeText() with a stale version error = nil, want it refused")
	}

	assertFiles(t, filepath.Dir(path), map[string]string{"14a.md": "Saved in an editor.\n", "14a.md.previous": "First.\n"})
}

func TestAReplacedTextKeepsTheModeOfItsFileAndAFirstWriteHasTheDefault(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Kept mode", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14b", Title: "First write", Document: criteria()})
	kept := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")
	writeText(t, kept, "Read.\n")
	if err := os.Chmod(kept, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, change := range []core.TextChange{
		{Label: "14a", Text: "Written.\n", Version: versionOf("Read.\n")},
		{Label: "14b", Text: "Written.\n", Version: versionOf("")},
	} {
		if _, err := workspace.ChangeText(change); err != nil {
			t.Fatal(err)
		}
	}

	for path, want := range map[string]os.FileMode{kept: 0o644, filepath.Join(filepath.Dir(kept), "14b.md"): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s has the mode %v, want %v", path, info.Mode().Perm(), want)
		}
	}
}

func TestAnIterationAnswersThePlaceOfItsTextOnceItIsWritten(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Without text"})
	if _, err := workspace.ChangeText(core.TextChange{Label: "1", Type: "iteration", Text: "Lessons.\n", Append: true}); err != nil {
		t.Fatal(err)
	}

	whole, wholeErr := workspace.ReadIteration("", "1")
	all, allErr := workspace.ReadIterations("", "")

	place := &core.TextPlace{Storage: "local", Path: "iterations/1.md"}
	if wholeErr != nil || !reflect.DeepEqual(whole.TextPlace, place) {
		t.Errorf("ReadIteration() = %+v, error %v; want the text at %+v", whole, wholeErr, place)
	}
	if allErr != nil || len(all.Iterations) != 2 || !reflect.DeepEqual(all.Iterations[0].TextPlace, place) || all.Iterations[1].TextPlace != nil {
		t.Errorf("ReadIterations() = %+v, error %v; want the first with the text at %+v and the second without", all, allErr, place)
	}
}

func TestAWriteThatFailsAfterTheTextWasMovedAsidePutsItBackAndNamesThePathAndWhatFailed(t *testing.T) {
	for name, prepare := range map[string]func(path string) error{
		"unreadable": func(path string) error {
			return errors.Join(os.WriteFile(path, []byte("Read.\n"), 0o600), os.Chmod(path, 0))
		},
		"dangling symbolic link": func(path string) error { return os.Symlink("missing.md", path) },
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			createProject(t, workspace, "feature-a")
			createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
			createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
			path := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := prepare(path); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}

			_, err = workspace.ChangeText(core.TextChange{Label: "14a", Text: "Mine.\n", Version: versionOf("Read.\n")})

			if want := "the text at " + path + " was not written, and it is back in its place: open "; err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("ChangeText() error = %v, want it to start with %q", err, want)
			}
			entries, readErr := os.ReadDir(filepath.Dir(path))
			after, statErr := os.Lstat(path)
			if readErr != nil || statErr != nil || len(entries) != 1 || after.Mode() != before.Mode() {
				t.Errorf("after the failed write the folder holds %v (%v) and the text is %v (%v), want only the text, as it was", entries, readErr, after, statErr)
			}
		})
	}
}

func TestARefusedWriteOfATextThatHasNoFileCreatesNoFolder(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})

	_, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Mine.\n", Version: versionOf("Never read.\n")})

	if err == nil {
		t.Error("ChangeText() with a version the text never had error = nil, want it refused")
	}
	if _, err := os.Stat(textsOf(home, "feature-a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder of the texts after the refusal: %v, want it not to exist", err)
	}
}
