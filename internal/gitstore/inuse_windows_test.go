package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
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

const newSpike = "sample/it01/K002/spike.md"

// openedOnceWritten has another program open the file of the new spike at the first try to put its folder in place,
// since the folder is there only during the write.
func openedOnceWritten(t *testing.T, root string, then func(closeIt func())) {
	t.Helper()
	written, opened := filepath.Join(root, ".git", "xp-new"), false
	t.Cleanup(inuse.HoldWhile(written, 1, func() {
		opened = true
		then(gittest.OpenAsAnotherProgram(t, filepath.Join(written, "spike.md")))
	}))
	t.Cleanup(func() {
		if !opened {
			t.Error("the new folder was put in its place without going by what another program holds")
		}
	})
}

func TestANewSpikeWithAFileThatAnotherProgramOpensForAMomentIsCreated(t *testing.T) {
	store, root := sample(t)
	openedOnceWritten(t, root, func(closeIt func()) { time.AfterFunc(500*time.Millisecond, closeIt) })

	mustWrite(t, store, "create", newSpike, titled("new"))

	checkContent(t, root, newSpike, titled("new"))
	checkStatus(t, root, "")
	noFileWrittenFor(t, root)
}

func TestANewSpikeWithAFileThatStaysOpenIsCreatedOnlyOnceItIsClosed(t *testing.T) {
	store, root := sample(t)
	var closeIt func()
	openedOnceWritten(t, root, func(closeFile func()) { closeIt = closeFile })

	err := write(store, "create", newSpike, titled("new"))

	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, ".git", "xp-new")+" ") || !strings.Contains(err.Error(), ", so nothing was written; try again once") {
		t.Fatalf("Write() error = %v, want one that names the new folder", err)
	}
	if _, err := os.Lstat(filepath.Dir(store.Path(newSpike))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the spike: %v, want none", err)
	}
	checkStatus(t, root, "")

	closeIt()
	mustWrite(t, store, "create", newSpike, titled("new"))
	checkContent(t, root, newSpike, titled("new"))
	noFileWrittenFor(t, root)
}
