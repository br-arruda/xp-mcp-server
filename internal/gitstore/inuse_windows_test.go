package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestARecordThatAnotherProgramHoldsOpenIsWrittenOnlyOnceItIsClosed(t *testing.T) {
	store, root := sample(t)
	closeIt := gittest.OpenAsAnotherProgram(t, store.Path(story))

	err := writeBoth(store)

	if err == nil || !strings.Contains(err.Error(), store.Path(story)+" ") || !strings.Contains(err.Error(), ", so nothing was written; try again once") {
		t.Errorf("Write() error = %v, want one that names the record that is open", err)
	}
	checkContent(t, root, "sample/project.md", "---\n---\n")
	checkContent(t, root, story, before)
	checkStatus(t, root, "")

	closeIt()
	if err := writeBoth(store); err != nil {
		t.Fatalf("Write() once the record is closed error = %v", err)
	}
	checkContent(t, root, story, before+"\nchanged\n")
}

// keepFromRemoval is another program that has file open.
func keepFromRemoval(t *testing.T, file string) (letRemove func()) {
	t.Helper()
	return gittest.OpenAsAnotherProgram(t, file)
}

// openedOnceWritten has another program open what xp has just written, which is there only during the write, at the
// first try of what goes by the name of tried.
func openedOnceWritten(t *testing.T, tried, written string, then func(closeIt func())) {
	t.Helper()
	opened := false
	t.Cleanup(inuse.HoldWhile(tried, 1, func() {
		opened = true
		then(gittest.OpenAsAnotherProgram(t, written))
	}))
	t.Cleanup(func() {
		if !opened {
			t.Error("what xp wrote was put in its place without going by what another program holds")
		}
	})
}

func TestANewSpikeWithAFileThatAnotherProgramOpensForAMomentIsCreated(t *testing.T) {
	store, root := sample(t)
	folder := filepath.Join(root, ".git", "xp-new")
	openedOnceWritten(t, folder, filepath.Join(folder, "spike.md"), func(closeIt func()) { time.AfterFunc(500*time.Millisecond, closeIt) })

	mustWrite(t, store, "create", newSpike, titled("new"))

	checkContent(t, root, newSpike, titled("new"))
	checkStatus(t, root, "")
	noFileWrittenFor(t, root)
}

func TestANewSpikeWithAFileThatStaysOpenIsCreatedOnlyOnceItIsClosed(t *testing.T) {
	store, root := sample(t)
	folder := filepath.Join(root, ".git", "xp-new")
	var closeIt func()
	openedOnceWritten(t, folder, filepath.Join(folder, "spike.md"), func(closeFile func()) { closeIt = closeFile })

	err := changeStoryAnd(store, newSpike)

	if err == nil || !strings.Contains(err.Error(), folder+" ") || !strings.Contains(err.Error(), ", so nothing was written; try again once") {
		t.Fatalf("Write() error = %v, want one that names the new folder", err)
	}
	if _, err := os.Lstat(filepath.Dir(store.Path(newSpike))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the spike: %v, want none", err)
	}
	checkContent(t, root, story, before)
	checkStatus(t, root, "")

	closeIt()
	if err := changeStoryAnd(store, newSpike); err != nil {
		t.Fatalf("Write() once the file is closed error = %v", err)
	}
	checkContent(t, root, story, titled("changed"))
	checkContent(t, root, newSpike, titled("new"))
	noFileWrittenFor(t, root)
}

func TestAWriteWhoseSecondFileStaysOpenBeforeItTakesItsPlaceIsUndoneWhole(t *testing.T) {
	const second = "sample/stories/S002.md"
	store, root := sample(t)
	mustWrite(t, store, "create story", second, titled("b"))
	var closeIt func()
	openedOnceWritten(t, store.Path(second), filepath.Join(root, ".git", "xp-new"), func(closeFile func()) { closeIt = closeFile })

	err := changeStoryAnd(store, second)

	if err == nil || !strings.Contains(err.Error(), ", so nothing was written; try again once") {
		t.Fatalf("Write() error = %v, want it refused", err)
	}
	checkContent(t, root, story, before)
	checkContent(t, root, second, titled("b"))
	checkStatus(t, root, "")

	closeIt()
	if err := changeStoryAnd(store, second); err != nil {
		t.Fatalf("Write() once the file is closed error = %v", err)
	}
	checkContent(t, root, second, titled("new"))
	noFileWrittenFor(t, root)
}

func changeStoryAnd(store gitstore.Store, other string) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, story)
		_, _ = fs.ReadFile(tree, other)
		return gitstore.Change{Message: "change both", Files: []records.File{
			{Path: story, Content: []byte(titled("changed"))}, {Path: other, Content: []byte(titled("new"))},
		}}, nil
	}, noAnswer)
}
