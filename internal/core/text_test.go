package core_test

import (
	"crypto/sha256"
	"encoding/hex"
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
