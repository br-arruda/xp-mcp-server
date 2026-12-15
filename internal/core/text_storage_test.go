package core_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheTextsWrittenAfterAChangeOfItemTextsGoToTheNewDestinationAndThoseWrittenBeforeStayWhereTheyAre(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	for _, label := range []string{"14a", "14b"} {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Texts", Document: criteria()})
	}
	changeItemTexts(t, workspace, "repository", "docs/iterations/")

	inRepository, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "In the repository.\n", Version: versionOf("")})
	if err != nil {
		t.Fatalf("ChangeText() into the repository error = %v", err)
	}
	changeItemTexts(t, workspace, "local", "texts/")
	local, err := workspace.ChangeText(core.TextChange{Label: "14b", Text: "Local.\n", Version: versionOf("")})
	if err != nil {
		t.Fatalf("ChangeText() back to the local folder error = %v", err)
	}

	if want := filepath.Join(checkout, "docs", "iterations", "1", "14a.md"); inRepository.Path != want {
		t.Errorf("the text written with item_texts in the repository is at %s, want %s", inRepository.Path, want)
	}
	if want := filepath.Join(filepath.Dir(databaseOf(home, "feature-a")), "texts", "1", "14b.md"); local.Path != want {
		t.Errorf("the text written with item_texts local is at %s, want %s", local.Path, want)
	}
	assertFiles(t, filepath.Join(checkout, "docs", "iterations", "1"), map[string]string{"14a.md": "In the repository.\n"})
	if read := readText(t, workspace, core.ItemLabels{Label: "14a"}); read.Path != inRepository.Path || read.Text != "In the repository.\n" {
		t.Errorf("ReadText() after item_texts went back to local = %+v, want the text in the repository", read)
	}
	for label, want := range map[string]core.TextPlace{
		"14a": {Storage: "repository", Path: "docs/iterations/1/14a.md"},
		"14b": {Storage: "local", Path: "texts/1/14b.md"},
	} {
		if item := readItem(t, workspace, label); item.TextPlace == nil || !reflect.DeepEqual(*item.TextPlace, want) {
			t.Errorf("the place of the text of story %s is %+v, want %+v", label, item.TextPlace, want)
		}
	}
}

func changeItemTexts(t *testing.T, workspace core.Workspace, storage, path string) {
	t.Helper()
	read := readSettings(t, workspace)
	if _, err := workspace.ChangeSettings(core.SettingsChange{
		Artifact: "item_texts", Storage: storage, Path: path, Version: read.Version,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAChangeOfItemTextsRecordsThePlaceOfEveryTextAtItsDefaultPlaceSoThatNoneGoesOutOfSight(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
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
	changeItemTexts(t, workspace, "local", "texts/")
	if _, err := workspace.ChangeText(core.TextChange{Label: "14c", Text: "Still where it was.\n", Append: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "S1"}); err != nil {
		t.Fatal(err)
	}

	changeItemTexts(t, workspace, "repository", "docs/iterations/")

	for labels, want := range map[core.ItemLabels]string{
		{Label: "1", Type: "iteration"}: filepath.Join(texts, "1.md"),
		{Label: "14a"}:                  filepath.Join(texts, "1", "14a.md"),
		{Label: "14b"}:                  filepath.Join(checkout, "docs", "iterations", "1", "14b.md"),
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

func TestAnItemMovedToAnotherIterationKeepsItsTextInTheStorageWhereItIs(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	changeItemTexts(t, workspace, "repository", "docs/iterations/")
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "First.\n", Version: versionOf("")}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Second.\n", Version: versionOf("First.\n")}); err != nil {
		t.Fatal(err)
	}
	changeItemTexts(t, workspace, "local", "iterations/")

	moved, err := workspace.ChangeItemPosition(core.ItemMove{Label: "14a", Version: read.Version, Iteration: "2"})

	place := &core.TextPlace{Storage: "repository", Path: "docs/iterations/2/14a.md"}
	if err != nil || !reflect.DeepEqual(moved.TextPlace, place) {
		t.Errorf("ChangeItemPosition() = %+v, error %v; want the text at %+v", moved, err, place)
	}
	assertFiles(t, filepath.Join(checkout, "docs", "iterations", "1"), map[string]string{})
	assertFiles(t, filepath.Join(checkout, "docs", "iterations", "2"), map[string]string{"14a.md": "Second.\n", "14a.md.previous": "First.\n"})
}

func TestTheLabelRuleAndTheDeletionLockHoldForTextsInTheRepository(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "../../x", Title: "Odd label", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "3", Title: "Deleted", Document: criteria()})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "3"}); err != nil {
		t.Fatal(err)
	}
	changeItemTexts(t, workspace, "repository", "docs/iterations/")

	for label, want := range map[string]string{
		"../../x": `the label "../../x" cannot be the name of a file, so no text can be kept for a record with it`,
		"3":       `"3" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`,
	} {
		_, readErr := workspace.ReadText(core.ItemLabels{Label: label})
		_, writeErr := workspace.ChangeText(core.TextChange{Label: label, Text: "Refused.\n", Append: true})

		for _, err := range []error{readErr, writeErr} {
			if err == nil || err.Error() != want {
				t.Errorf("reading or writing the text of %q error = %v, want %q", label, err, want)
			}
		}
	}
	if entries, err := os.ReadDir(checkout); err != nil || len(entries) != 1 {
		t.Errorf("the checkout holds %v, error %v; want only its .git", entries, err)
	}
}
