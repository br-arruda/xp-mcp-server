package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Each changes the story 1, or what is named, with the version it read.
var writes = map[string]struct {
	change func(*testing.T, core.Workspace) error
	target string
}{
	"status": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.ChangeItemStatus(core.StatusChange{Number: "1", Version: readItem(t, w, "1").Version, Status: "in_progress"}))
	}, "sample/stories/S001.md"},
	"discard": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.ChangeItemStatus(core.StatusChange{Number: "1", Version: readItem(t, w, "1").Version, Status: "discarded", Reason: "a"}))
	}, "sample/stories/S001.md"},
	"fields": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.ChangeItem(core.ItemChange{Number: "1", Version: readItem(t, w, "1").Version, Fields: map[string]any{"title": "b"}}))
	}, "sample/stories/S001.md"},
	"sections": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.ChangeItem(core.ItemChange{Number: "1", Version: readItem(t, w, "1").Version, Fields: map[string]any{"acceptance_criteria": "b"}}))
	}, "sample/stories/S001.md"},
	"text": {func(t *testing.T, w core.Workspace) error {
		read, err := w.ReadText(core.ItemName{Number: "1"})
		if err != nil {
			return err
		}
		return errorOf(w.ChangeText(core.TextChange{Number: "1", Version: read.Version, Text: "\n## Acceptance criteria\n\nnew\n"}))
	}, "sample/stories/S001.md"},
	"text added": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.ChangeText(core.TextChange{Number: "1", Append: true, Text: "\n## Notes\n"}))
	}, "sample/stories/S001.md"},
	"text of an iteration": {func(t *testing.T, w core.Workspace) error {
		read, err := w.ReadText(core.ItemName{Number: "1", Type: "iteration"})
		if err != nil {
			return err
		}
		return errorOf(w.ChangeText(core.TextChange{Number: "1", Type: "iteration", Version: read.Version, Text: "new\n"}))
	}, "sample/iterations/01.md"},
	"move": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.MoveItems(core.ItemMove{Numbers: []string{"1"}, Iteration: "2"}))
	}, "sample/stories/S001.md"},
	"close": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.CloseIteration(core.IterationClosing{Number: "3"}))
	}, "sample/iterations/03.md"},
	"delete": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.DeleteItem(core.ItemName{Number: "1"}))
	}, "sample/stories/S001.md"},
	"recover": {func(t *testing.T, w core.Workspace) error {
		return errorOf(w.RecoverItem(core.ItemRecovery{Number: "4", Status: "pending"}))
	}, "sample/stories/S004.md"},
	"settings": {func(t *testing.T, w core.Workspace) error {
		settings, err := w.ReadSettings("sample")
		if err != nil {
			t.Fatal(err)
		}
		return errorOf(w.ChangeSettings(core.SettingsChange{Project: "sample", LanguageMode: "user", Version: settings.Version}))
	}, "sample/project.md"},
}

const ignored = "ignored by the person"

// Each makes what is in a file wait, or keeps it out of the commits.
var waits = map[string]func(t *testing.T, file string){
	"in an iteration whose file has almost its name": func(t *testing.T, _ string) {
		for _, name := range []string{"1.md", "3.md"} {
			renameByHand(t, "sample/iterations/0"+name, "sample/iterations/"+name)
		}
	},
	"broken": func(t *testing.T, file string) {
		replaceByHand(t, file, "---\n", "---\nstatus: [\n")
	},
	"with its number given twice": func(t *testing.T, file string) {
		writeByHand(t, strings.NewReplacer("stories/S", "bugs/B", "iterations/0", "iterations/it0").Replace(file), files(t)["projects/"+file])
	},
	ignored: func(t *testing.T, _ string) {
		writeByHand(t, "sample/.gitignore", "*.md\n")
		gittest.Git(t, repository(), "rm", "-r", "--cached", "--quiet", ".")
		gittest.Git(t, repository(), "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--message", "ignored")
	},
}

func TestNoWriteOfAnyKindLosesWhatWasAddedByHandToATargetThatWaits(t *testing.T) {
	const added = "PRECIOUS"
	workspace := newProject(t)
	for _, title := range []string{"a", "b", "c", "d"} {
		createStory(t, workspace, "1", title)
	}
	deleteItem(t, workspace, "4")
	createIteration(t, workspace, "Third")
	start := filepath.Join(t.TempDir(), "start")
	if err := os.Rename(repository(), start); err != nil {
		t.Fatal(err)
	}
	for place, wait := range waits {
		for name, write := range writes {
			t.Run(name+" "+place, func(t *testing.T) {
				startAgainFrom(t, start)
				writeByHand(t, write.target, files(t)["projects/"+write.target]+"\n"+added+"\n")
				wait(t, write.target)

				err := write.change(t, workspace)

				if !isKept(t, added) {
					t.Errorf("what was added by hand is in no file and no commit; the write answered %v", err)
				}
				if place == ignored && err != nil {
					t.Errorf("the write of what the person ignores error = %v", err)
				}
			})
		}
	}
}

func startAgainFrom(t *testing.T, start string) {
	t.Helper()
	if err := errors.Join(os.RemoveAll(repository()), os.CopyFS(repository(), os.DirFS(start))); err != nil {
		t.Fatal(err)
	}
}

func isKept(t *testing.T, text string) bool {
	t.Helper()
	for _, content := range files(t) {
		if strings.Contains(content, text) {
			return true
		}
	}
	return strings.Contains(gittest.Git(t, repository(), "log", "--all", "--patch"), text)
}

func TestNothingIsCreatedInNorMovedToAnIterationWhoseFileHasAlmostItsName(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	renameByHand(t, "sample/iterations/02.md", "sample/iterations/2.md")
	before := files(t)

	_, created := workspace.CreateStory(core.NewItem{Iteration: "2", Title: "b", AcceptanceCriteria: "b"})
	_, moved := workspace.MoveItems(core.ItemMove{Numbers: []string{"1"}, Iteration: "2"})

	checkRefused(t, "CreateStory()", created, filepath.FromSlash("sample/iterations/2.md: "), "rename it to 02.md")
	checkRefused(t, "MoveItems()", moved, filepath.FromSlash("sample/iterations/2.md: "), "rename it to 02.md")
	checkSameFiles(t, before)
}
