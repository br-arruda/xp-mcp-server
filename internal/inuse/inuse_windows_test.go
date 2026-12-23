package inuse_test

import (
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
)

func TestAFileThatAnotherProgramKeepsOpenIsNotReplacedAndIsOnceItIsClosed(t *testing.T) {
	written, target := twoFiles(t)
	closeIt := gittest.OpenAsAnotherProgram(t, target)
	err := inuse.Replace(written, target, nil)
	if err == nil || !strings.HasPrefix(err.Error(), target+" ") || !strings.Contains(err.Error(), ", so nothing was written; try again once") {
		t.Fatalf("Replace() of an open file error = %v, want one that names it", err)
	}
	checkContent(t, target, "before")
	closeIt()
	if err := inuse.Replace(written, target, nil); err != nil {
		t.Fatalf("Replace() of a closed file error = %v", err)
	}
	checkContent(t, target, "after")
}

func TestAFileThatAnotherProgramClosesSoonIsReplacedWithNoError(t *testing.T) {
	written, target := twoFiles(t)
	closeIt := gittest.OpenAsAnotherProgram(t, target)
	timer := time.AfterFunc(500*time.Millisecond, closeIt)
	t.Cleanup(func() { timer.Stop() })
	if err := inuse.Replace(written, target, nil); err != nil {
		t.Fatalf("Replace() error = %v", err)
	}
	checkContent(t, target, "after")
}
