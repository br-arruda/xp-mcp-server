package gitstore_test

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func writeBoth(store gitstore.Store) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, "sample/project.md")
		_, _ = fs.ReadFile(tree, story)
		return gitstore.Change{Message: "edit both", Files: []records.File{
			{Path: "sample/project.md", Content: []byte("---\ntitle: changed\n---\n")},
			{Path: story, Content: []byte(before + "\nchanged\n")},
		}}, nil
	}, noAnswer)
}

func TestARecordThatAnotherProgramKeepsOpenOnWindowsLeavesEveryFileAsItWasUntilItIsClosed(t *testing.T) {
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	release := inuse.Hold(store.Path(story), math.MaxInt)

	err := writeBoth(store)

	if err == nil || !strings.Contains(err.Error(), store.Path(story)+" is in use by another program, so nothing was written; try again") {
		t.Errorf("Write() error = %v, want one that names the record that is in use", err)
	}
	checkContent(t, root, "sample/project.md", "---\n---\n")
	checkContent(t, root, story, before)
	checkCommits(t, root, "create story A sample/it01/S001.md")
	checkStatus(t, root, "")
	if _, err := os.Lstat(filepath.Join(root, ".git", "xp-new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file written for the record: %v, want none", err)
	}

	release()
	if err := writeBoth(store); err != nil {
		t.Fatalf("Write() once the record is closed error = %v", err)
	}
	checkContent(t, root, story, before+"\nchanged\n")
	checkCommits(t, root, "edit both M sample/it01/S001.md M sample/project.md")
}

func TestARecordThatAnotherProgramOpensForAMomentOnWindowsIsRemovedAndMoved(t *testing.T) {
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.Hold(store.Path(story), 3))
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	t.Cleanup(inuse.Hold(store.Path("sample/it01/S002.md"), 3))

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, story)
		_, _ = fs.ReadFile(tree, "sample/it01/S002.md")
		return gitstore.Change{Message: "remove and move", Removed: []string{story},
			Moves: []records.Move{{From: "sample/it01/S002.md", To: "sample/it01/S003.md"}}}, nil
	}, noAnswer)

	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkContent(t, root, "sample/it01/S003.md", before)
	checkCommits(t, root, "remove and move D sample/it01/S001.md D sample/it01/S002.md A sample/it01/S003.md")
}
