package core_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAnItemMovedToAnotherIterationTakesTheFileOfItsTextAndItsPreviousCopyAlong(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	recorded := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Recorded", Document: criteria()})
	unrecorded := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14b", Title: "At the default place", Document: criteria()})
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "First.\n", Version: versionOf("")}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Second.\n", Version: versionOf("First.\n")}); err != nil {
		t.Fatal(err)
	}
	texts := textsOf(home, "feature-a")
	writeText(t, filepath.Join(texts, "1", "14b.md"), "Written by hand.\n")

	for _, read := range []core.Item{recorded, unrecorded} {
		moved, err := workspace.ChangeItemPosition(core.ItemMove{Label: read.Label, Version: read.Version, Iteration: "2"})

		place := &core.TextPlace{Storage: "local", Path: "iterations/2/" + read.Label + ".md"}
		if err != nil || moved.Iteration != "2" || !reflect.DeepEqual(moved.TextPlace, place) {
			t.Errorf("ChangeItemPosition(%s) = %+v, error %v; want it in iteration 2 with its text at %+v", read.Label, moved, err, place)
		}
	}
	assertFiles(t, filepath.Join(texts, "1"), map[string]string{})
	assertFiles(t, filepath.Join(texts, "2"), map[string]string{
		"14a.md": "Second.\n", "14a.md.previous": "First.\n", "14b.md": "Written by hand.\n",
	})
	if text := readText(t, workspace, core.ItemLabels{Label: "14b"}); text.Path != filepath.Join(texts, "2", "14b.md") {
		t.Errorf("ReadText() after the move = %+v, want it read in the folder of iteration 2", text)
	}
}

func TestAnItemWhoseTextCannotGoToTheOtherIterationIsNotMovedAndNothingChanges(t *testing.T) {
	for _, taken := range []string{"14a.md", "14a.md.previous"} {
		t.Run(taken, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			createProject(t, workspace, "feature-a")
			createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
			createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
			read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
			texts := textsOf(home, "feature-a")
			writeText(t, filepath.Join(texts, "1", "14a.md"), "Mine.\n")
			writeText(t, filepath.Join(texts, "1", "14a.md.previous"), "Mine before.\n")
			writeText(t, filepath.Join(texts, "2", taken), "Already there.\n")

			_, err := workspace.ChangeItemPosition(core.ItemMove{Label: "14a", Version: read.Version, Iteration: "2"})

			want := `the text of story "14a" cannot go to iteration "2", because ` + filepath.Join(texts, "2", taken) +
				" already exists; nothing was moved"
			if err == nil || err.Error() != want {
				t.Errorf("ChangeItemPosition() error = %v, want %q", err, want)
			}
			if item := readItem(t, workspace, "14a"); item.Iteration != "1" || item.TextPlace != nil {
				t.Errorf("the story after the refused move = %+v, want it in iteration 1 with no place recorded", item)
			}
			assertFiles(t, filepath.Join(texts, "1"), map[string]string{"14a.md": "Mine.\n", "14a.md.previous": "Mine before.\n"})
			assertFiles(t, filepath.Join(texts, "2"), map[string]string{taken: "Already there.\n"})
		})
	}
}

func TestAnItemMovedWithARecordedPlaceAndNoFileGetsThePlaceItHasInTheNewIteration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	if _, err := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Removed by the person.\n", Append: true}); err != nil {
		t.Fatal(err)
	}
	texts := textsOf(home, "feature-a")
	if err := os.Remove(filepath.Join(texts, "1", "14a.md")); err != nil {
		t.Fatal(err)
	}

	moved, err := workspace.ChangeItemPosition(core.ItemMove{Label: "14a", Version: read.Version, Iteration: "2"})

	place := &core.TextPlace{Storage: "local", Path: "iterations/2/14a.md"}
	if err != nil || !reflect.DeepEqual(moved.TextPlace, place) {
		t.Errorf("ChangeItemPosition() = %+v, error %v; want the text at %+v", moved, err, place)
	}
}
