package core_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheTextOfAStoryIsReadWholeFromItsFileUnderTheFolderOfItsIteration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Texts", Document: criteria()})
	path := filepath.Join(textsOf(home, "feature-a"), "1", "14a.md")
	content := "# Context\n\nWhy the story exists.\n"
	writeText(t, path, content)

	text, err := workspace.ReadText(core.ItemLabels{Label: "14a"})
	if err != nil {
		t.Fatalf("ReadText() error = %v", err)
	}

	want := core.Text{Project: "feature-a", Type: "story", Label: "14a", Path: path, Text: content, Version: versionOf(content)}
	if !reflect.DeepEqual(text, want) {
		t.Errorf("ReadText() = %+v, want %+v", text, want)
	}
}

func TestTheTextOfAnIterationIsReadFromTheFileNamedByItsLabelEvenWhenAStoryHasTheSameLabel(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Same label", Document: criteria()})
	path := filepath.Join(textsOf(home, "feature-a"), "1.md")
	content := "# Review\n\nWhat went well.\n"
	writeText(t, path, content)
	writeText(t, filepath.Join(textsOf(home, "feature-a"), "1", "1.md"), "The story.\n")

	text, err := workspace.ReadText(core.ItemLabels{Label: "1", Type: "iteration"})
	if err != nil {
		t.Fatalf("ReadText() error = %v", err)
	}

	want := core.Text{Project: "feature-a", Type: "iteration", Label: "1", Path: path, Text: content, Version: versionOf(content)}
	if !reflect.DeepEqual(text, want) {
		t.Errorf("ReadText() = %+v, want %+v", text, want)
	}
}

func TestATextNotYetWrittenIsReadEmptyWithItsPathAndTheVersionOfTheEmptyTextCreatingNothing(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Unwritten", Document: map[string]any{"uncertainties": []any{"Why?"}, "time_box": "1h"}})

	spike, spikeErr := workspace.ReadText(core.ItemLabels{Label: "S1"})
	iteration, iterationErr := workspace.ReadText(core.ItemLabels{Label: "1", Type: "iteration"})

	texts := textsOf(home, "feature-a")
	want := []core.Text{
		{Project: "feature-a", Type: "spike", Label: "S1", Path: filepath.Join(texts, "1", "S1.md"), Version: versionOf("")},
		{Project: "feature-a", Type: "iteration", Label: "1", Path: filepath.Join(texts, "1.md"), Version: versionOf("")},
	}
	if got := []core.Text{spike, iteration}; spikeErr != nil || iterationErr != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ReadText() = %+v, errors %v and %v; want %+v", got, spikeErr, iterationErr, want)
	}
	if _, err := os.Stat(texts); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder of the texts after reading: %v, want it not to exist", err)
	}
}

func TestATextIsAnsweredByteForByteWhateverItHolds(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Empty file", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Not UTF-8", Document: criteria()})
	texts := textsOf(home, "feature-a")
	notUTF8 := "---\ntitle: x\n---\n\xff\xfe\x00 latin-1 \xe9\r\nno final newline"
	writeText(t, filepath.Join(texts, "1", "1.md"), "")
	writeText(t, filepath.Join(texts, "1", "2.md"), notUTF8)

	for label, content := range map[string]string{"1": "", "2": notUTF8} {
		text, err := workspace.ReadText(core.ItemLabels{Label: label})

		if err != nil || text.Text != content || text.Version != versionOf(content) {
			t.Errorf("ReadText(%q) = %+v, error %v; want the text %q with version %s", label, text, err, content, versionOf(content))
		}
	}
}

func textsOf(home, project string) string {
	return filepath.Join(filepath.Dir(databaseOf(home, project)), "iterations")
}

func writeText(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func versionOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])[:16]
}

func TestTheTextOfARecordThatIsNotThereOrOfAnotherTypeIsRefusedWithTheWordsOfTheOtherReads(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Kept", Document: criteria()})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Deleted", Document: criteria()})
	if _, err := workspace.DeleteItem(core.ItemLabels{Label: "2"}); err != nil {
		t.Fatal(err)
	}

	for _, refused := range []struct {
		labels core.ItemLabels
		want   string
	}{
		{core.ItemLabels{Label: "7"}, `story or spike "7" does not exist in project "feature-a"`},
		{core.ItemLabels{Label: "7", Type: "iteration"}, `iteration "7" does not exist in project "feature-a"`},
		{core.ItemLabels{Label: "1", Type: "spike"}, `"1" is a story, not a spike`},
		{core.ItemLabels{Label: "2"}, `"2" is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`},
	} {
		text, err := workspace.ReadText(refused.labels)

		if err == nil || err.Error() != refused.want || text != (core.Text{}) {
			t.Errorf("ReadText(%+v) = %+v, error %v; want nothing and %q", refused.labels, text, err, refused.want)
		}
	}
}

func TestTheTextOfADoneItemOfADiscardedItemAndOfAClosedIterationIsStillRead(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	story := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Done", Document: criteria()})
	for _, status := range []string{"in_progress", "done"} {
		var err error
		if story, err = workspace.ChangeItemStatus(core.StatusChange{Label: "1", Version: story.Version, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	discarded := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "2", Title: "Discarded", Document: criteria()})
	_, err := workspace.ChangeItemStatus(core.StatusChange{Label: "2", Version: discarded.Version, Status: "discarded", Reason: "Replaced"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CloseIteration(core.IterationClosing{Label: "1", Reason: "Story 2 was replaced"}); err != nil {
		t.Fatal(err)
	}
	texts := textsOf(home, "feature-a")
	writeText(t, filepath.Join(texts, "1.md"), "Lessons.\n")
	writeText(t, filepath.Join(texts, "1", "1.md"), "Results.\n")
	writeText(t, filepath.Join(texts, "1", "2.md"), "Why it was dropped.\n")

	for _, read := range []struct {
		labels core.ItemLabels
		text   string
	}{
		{core.ItemLabels{Label: "1", Type: "iteration"}, "Lessons.\n"},
		{core.ItemLabels{Label: "1", Type: "story"}, "Results.\n"},
		{core.ItemLabels{Label: "2"}, "Why it was dropped.\n"},
	} {
		text, err := workspace.ReadText(read.labels)

		if err != nil || text.Text != read.text {
			t.Errorf("ReadText(%+v) = %+v, error %v; want the text %q", read.labels, text, err, read.text)
		}
	}
}

func TestNoLabelMakesTheTextBeReadOutsideTheFolderOfTheTexts(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	outside := filepath.Join(home, "outside")
	writeText(t, outside+".md", "Not a text of the project.\n")
	writeText(t, filepath.Join(textsOf(home, "feature-a"), "x.md"), "Not the text of story ../x.\n")
	labels := []string{"../x", "a/b", "..", ".", outside, "/", "//", "x/", "a\x00b"}

	for i, label := range labels {
		createIteration(t, workspace, core.NewIteration{Label: label, Title: "Odd iteration " + label})
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Odd story " + label, Document: criteria()})
		createStory(t, workspace, core.NewItem{Iteration: label, Label: fmt.Sprint("in-", i), Title: "Story of an odd iteration", Document: criteria()})
	}

	for i, label := range labels {
		want := fmt.Sprintf("the label %q cannot be the name of a file, so no text can be kept for a record with it", label)
		for _, labels := range []core.ItemLabels{{Label: label, Type: "iteration"}, {Label: label}, {Label: fmt.Sprint("in-", i)}} {
			text, err := workspace.ReadText(labels)

			if err == nil || err.Error() != want || text != (core.Text{}) {
				t.Errorf("ReadText(%+v) = %+v, error %v; want nothing and %q", labels, text, err, want)
			}
		}
	}
}
