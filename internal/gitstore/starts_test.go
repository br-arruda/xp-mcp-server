package gitstore_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// startsOfGit answers what each git that the test starts from now on was asked, without the settings that xp gives it.
func startsOfGit(t *testing.T) func() []string {
	t.Helper()
	var held sync.Mutex
	var starts []string
	gittest.BeforeGit(t, "*", func(call *standin.Call) standin.Then {
		args := call.Args
		for len(args) > 1 && args[0] == "-c" {
			args = args[2:]
		}
		held.Lock()
		starts = append(starts, strings.Join(args, " "))
		held.Unlock()
		return standin.GoOn
	})
	return func() []string {
		held.Lock()
		defer held.Unlock()
		return append([]string(nil), starts...)
	}
}

// On Windows each start of git costs tens of milliseconds, which a person waits for at every write.
func TestAWriteStartsGitTenTimes(t *testing.T) {
	store, _ := sample(t)
	starts := startsOfGit(t)

	mustWrite(t, store, "change story", story, strings.Replace(before, "title: a", "title: b", 1))

	if got := starts(); len(got) != 10 {
		t.Errorf("the write started git %d times, want 10:\n%s", len(got), strings.Join(got, "\n"))
	}
}
