package core_test

import (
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
