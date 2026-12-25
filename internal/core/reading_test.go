package core_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
)

func TestWhatIsReadToBeWrittenWaitsForTheWriteInCourseAsAWriteDoes(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "As it was committed")
	held, err := os.OpenFile(filepath.Join(repository(), ".git", "xp-lock"), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Take(held, lock.Alone); err != nil {
		t.Fatal(err)
	}
	replaceByHand(t, "sample/it01/S001.md", "As it was committed", "As it is now")
	// What only reads waits for 2 seconds.
	time.AfterFunc(3*time.Second, func() { _ = held.Close() })
	again, err := workspace.Again()
	if err != nil {
		t.Fatal(err)
	}
	reading := again.AsItIsHere()

	item, err := reading.ReadItem(core.ItemName{Number: "1"})

	if err != nil || item.Title != "As it is now" || len(reading.ReadingNotices()) > 0 {
		t.Errorf("ReadItem() = %q (%v), with the notices %q; want the item as it is after the write, and none", item.Title, err, reading.ReadingNotices())
	}
}
