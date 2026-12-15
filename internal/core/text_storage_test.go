package core_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheTextsWrittenAfterAChangeOfItemTextsGoUnderTheNewPathAndThoseWrittenBeforeStayWhereTheyAre(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	for _, label := range []string{"14a", "14b"} {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Texts", Document: criteria()})
	}
	folder := filepath.Dir(databaseOf(home, "feature-a"))
	changeItemTexts(t, workspace, "texts/")

	before, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Before.\n", Version: versionOf("")})
	if err != nil {
		t.Fatalf("ChangeText() under the first path error = %v", err)
	}
	changeItemTexts(t, workspace, "notes/")
	after, err := workspace.ChangeText(core.TextChange{Label: "14b", Text: "After.\n", Version: versionOf("")})
	if err != nil {
		t.Fatalf("ChangeText() under the second path error = %v", err)
	}

	if want := filepath.Join(folder, "texts", "1", "14a.md"); before.Path != want {
		t.Errorf("the text written under texts/ is at %s, want %s", before.Path, want)
	}
	if want := filepath.Join(folder, "notes", "1", "14b.md"); after.Path != want {
		t.Errorf("the text written under notes/ is at %s, want %s", after.Path, want)
	}
	if read := readText(t, workspace, core.ItemLabels{Label: "14a"}); read.Path != before.Path || read.Text != "Before.\n" {
		t.Errorf("ReadText() after the path changed = %+v, want the text where it was written", read)
	}
	for label, want := range map[string]core.TextPlace{
		"14a": {Storage: "local", Path: "texts/1/14a.md"},
		"14b": {Storage: "local", Path: "notes/1/14b.md"},
	} {
		if item := readItem(t, workspace, label); item.TextPlace == nil || !reflect.DeepEqual(*item.TextPlace, want) {
			t.Errorf("the place of the text of story %s is %+v, want %+v", label, item.TextPlace, want)
		}
	}
}

func changeItemTexts(t *testing.T, workspace core.Workspace, path string) {
	t.Helper()
	read := readSettings(t, workspace)
	if _, err := workspace.ChangeSettings(core.SettingsChange{
		Artifact: "item_texts", Storage: "local", Path: path, Version: read.Version,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAChangeOfItemTextsRecordsThePlaceOfEveryTextAtItsDefaultPlaceSoThatNoneGoesOutOfSight(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Written by hand", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14b", Title: "Without a text", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14c", Title: "Written by the server", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Deleted", Document: timeBoxed()})
	texts := textsOf(home, "feature-a")
	for path, content := range map[string]string{
		filepath.Join(texts, "1.md"):        "The iteration, by hand.\n",
		filepath.Join(texts, "1", "14a.md"): "The story, by hand.\n",
		filepath.Join(texts, "1", "S1.md"):  "The spike, by hand.\n",
	} {
		writeText(t, path, content)
	}
	if _, err := workspace.ChangeText(core.TextChange{Label: "14c", Text: "Through the server.\n", Append: true}); err != nil {
		t.Fatal(err)
	}
	changeItemTexts(t, workspace, "texts/")
	if _, err := workspace.ChangeText(core.TextChange{Label: "14c", Text: "Still where it was.\n", Append: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "S1"}); err != nil {
		t.Fatal(err)
	}

	changeItemTexts(t, workspace, "notes/")

	folder := filepath.Dir(databaseOf(home, "feature-a"))
	for labels, want := range map[core.ItemLabels]string{
		{Label: "1", Type: "iteration"}: filepath.Join(texts, "1.md"),
		{Label: "14a"}:                  filepath.Join(texts, "1", "14a.md"),
		{Label: "14b"}:                  filepath.Join(folder, "notes", "1", "14b.md"),
		{Label: "14c"}:                  filepath.Join(texts, "1", "14c.md"),
	} {
		if read := readText(t, workspace, labels); read.Path != want {
			t.Errorf("ReadText(%+v) after the change is at %s, want %s", labels, read.Path, want)
		}
	}
	if text := readText(t, workspace, core.ItemLabels{Label: "14a"}).Text; text != "The story, by hand.\n" {
		t.Errorf("ReadText(14a) after the change = %q, want the text written by hand", text)
	}
	deleted, err := workspace.ReadDeletedItem(core.ItemLabels{Label: "S1"})
	if want := (core.TextPlace{Storage: "local", Path: "iterations/1/S1.md"}); err != nil || deleted.TextPlace == nil || *deleted.TextPlace != want {
		t.Errorf("ReadDeletedItem(S1) = %+v, error %v; want its text at %+v", deleted, err, want)
	}
}

func TestAnItemMovedToAnotherIterationKeepsItsTextUnderThePathWhereItIs(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	changeItemTexts(t, workspace, "texts/")
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "First.\n", Version: versionOf("")}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Second.\n", Version: versionOf("First.\n")}); err != nil {
		t.Fatal(err)
	}
	changeItemTexts(t, workspace, "notes/")

	moved, err := workspace.ChangeItemPosition(core.ItemMove{Label: "14a", Version: read.Version, Iteration: "2"})

	place := &core.TextPlace{Storage: "local", Path: "texts/2/14a.md"}
	if err != nil || !reflect.DeepEqual(moved.TextPlace, place) {
		t.Errorf("ChangeItemPosition() = %+v, error %v; want the text at %+v", moved, err, place)
	}
	folder := filepath.Dir(databaseOf(home, "feature-a"))
	assertFiles(t, filepath.Join(folder, "texts", "1"), map[string]string{})
	assertFiles(t, filepath.Join(folder, "texts", "2"), map[string]string{"14a.md": "Second.\n", "14a.md.previous": "First.\n"})
}

func TestAPlaceThroughAFileHoldsNoTextSoThatTheProjectIsNotLocked(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	read := createStory(t, workspace, core.NewItem{Iteration: "2", Label: "s8", Title: "No text", Document: criteria()})
	database := databaseOf(home, "feature-a")
	if err := execBypassingTheProduct(t, database,
		`UPDATE records SET document = json_set(document, '$.storage', json('{"item_texts":{"storage":"local","path":"xp.db"}}')) WHERE type = 'project'`); err != nil {
		t.Fatal(err)
	}

	text, readErr := workspace.ReadText(core.ItemLabels{Label: "s8"})
	_, writeErr := workspace.ChangeText(core.TextChange{Label: "s8", Text: "Refused.\n", Append: true})
	changeItemTexts(t, workspace, "iterations/")
	moved, moveErr := workspace.ChangeItemPosition(core.ItemMove{Label: "s8", Version: read.Version, Iteration: "1"})

	if readErr != nil || text.Text != "" || text.Version != versionOf("") {
		t.Errorf("ReadText() under a file = %+v, error %v; want it read empty", text, readErr)
	}
	if writeErr == nil || !strings.Contains(writeErr.Error(), database) {
		t.Errorf("ChangeText() under a file error = %v, want one naming %s", writeErr, database)
	}
	if moveErr != nil || moved.Iteration != "1" {
		t.Errorf("ChangeItemPosition() = %+v, error %v; want the story in iteration 1", moved, moveErr)
	}
}
