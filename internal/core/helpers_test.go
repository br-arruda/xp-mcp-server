package core_test

import (
	"cmp"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const origin = "https://example.com/acme/repo.git"

func openWorkspace(t *testing.T, checkout string) core.Workspace {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func newWorkspace(t *testing.T) core.Workspace {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	return openWorkspace(t, gittest.NewCheckout(t, origin))
}

// It has the project sample with iterations 1 and 2, both open and empty.
func newProject(t *testing.T) core.Workspace {
	t.Helper()
	workspace := newWorkspace(t)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	createIteration(t, workspace, "Second")
	return workspace
}

func createProject(t *testing.T, workspace core.Workspace, label string) {
	t.Helper()
	if _, err := workspace.CreateProject(core.NewProject{Label: label}); err != nil {
		t.Fatal(err)
	}
}

func createIteration(t *testing.T, workspace core.Workspace, title string) core.Iteration {
	t.Helper()
	iteration, err := workspace.CreateIteration(core.NewIteration{Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return iteration
}

func createStory(t *testing.T, workspace core.Workspace, iteration, title string) core.Item {
	t.Helper()
	story, err := workspace.CreateStory(core.NewItem{Iteration: iteration, Title: title, AcceptanceCriteria: "- [x] It works."})
	if err != nil {
		t.Fatal(err)
	}
	return story
}

func createSpike(t *testing.T, workspace core.Workspace, iteration, title string) core.Item {
	t.Helper()
	spike, err := workspace.CreateSpike(core.NewItem{Iteration: iteration, Title: title, Uncertainties: "- Does it?", TimeBox: "2h"})
	if err != nil {
		t.Fatal(err)
	}
	return spike
}

func readItem(t *testing.T, workspace core.Workspace, number string) core.Item {
	t.Helper()
	item, err := workspace.ReadItem(core.ItemName{Number: number})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

// fieldsOf leaves out the text, which has a version of its own.
func fieldsOf(item core.Item) core.Item {
	item.Sections = nil
	return item
}

// changeStatus gives to what is done the outcome that the change left out.
func changeStatus(t *testing.T, workspace core.Workspace, change core.StatusChange) core.Item {
	t.Helper()
	if change.Status == "done" {
		change.Decisions, change.Result = cmp.Or(change.Decisions, "none"), cmp.Or(change.Result, "It is kept.")
	}
	change.Version = readItem(t, workspace, change.Number).Version
	item, err := workspace.ChangeItemStatus(change)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func deleteItem(t *testing.T, workspace core.Workspace, number string) core.Item {
	t.Helper()
	item, err := workspace.DeleteItem(core.ItemName{Number: number})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func closeIteration(t *testing.T, workspace core.Workspace, closing core.IterationClosing) core.Iteration {
	t.Helper()
	iteration, err := workspace.CloseIteration(closing)
	if err != nil {
		t.Fatal(err)
	}
	return iteration
}

func readBacklog(t *testing.T, workspace core.Workspace) core.Backlog {
	t.Helper()
	backlog, err := workspace.ReadBacklog("")
	if err != nil {
		t.Fatal(err)
	}
	return backlog
}

func readText(t *testing.T, workspace core.Workspace, name core.ItemName) core.Text {
	t.Helper()
	text, err := workspace.ReadText(name)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func repository() string {
	return filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")
}

func pathOf(path string) string {
	return filepath.Join(repository(), "projects", filepath.FromSlash(path))
}

func writeByHand(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(pathOf(path)), 0o700), os.WriteFile(pathOf(path), []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func replaceByHand(t *testing.T, path, old, replacement string) {
	t.Helper()
	content, err := os.ReadFile(pathOf(path))
	if err != nil || !strings.Contains(string(content), old) {
		t.Fatalf("%s = %s (%v), want it with %q", path, content, err, old)
	}
	writeByHand(t, path, strings.Replace(string(content), old, replacement, 1))
}

// files answers what is in the repository, without the file of xp that is of no project.
func files(t *testing.T) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := fs.WalkDir(os.DirFS(repository()), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			if path == ".git" {
				return fs.SkipDir
			}
			return err
		}
		content, err := os.ReadFile(filepath.Join(repository(), path))
		all[path] = string(content)
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	delete(all, ".gitignore")
	return all
}

func checkSameFiles(t *testing.T, before map[string]string) {
	t.Helper()
	if after := files(t); !maps.Equal(after, before) {
		t.Errorf("files = %v, want them as before, %v", after, before)
	}
}

func checkRefused(t *testing.T, call string, err error, says ...string) {
	t.Helper()
	for _, part := range says {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%s error = %v, want one with %q", call, err, part)
		}
	}
}

func lastCommits(t *testing.T, count string) string {
	t.Helper()
	return gittest.Git(t, repository(), "log", "--format=%s", "-"+count)
}

func errorOf[T any](_ T, err error) error { return err }

func renameByHand(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(pathOf(from), pathOf(to)); err != nil {
		t.Fatal(err)
	}
}
