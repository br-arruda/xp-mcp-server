package gitstore_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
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
