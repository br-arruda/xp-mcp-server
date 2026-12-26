package gitstore_test

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestOnlyOnMacOSTheGitThatWritesOrExchangesTheRecordsIsToldToWaitForTheDisk(t *testing.T) {
	for name, onMacOS := range map[string]bool{"here": runtime.GOOS == "darwin", "on macOS": true, "elsewhere": false} {
		t.Run(name, func(t *testing.T) {
			if name != "here" {
				gitstore.OnMacOS(t, onMacOS)
			}
			here, _, _ := twoHosts(t)
			var held sync.Mutex
			told := map[string][]string{}
			gittest.BeforeGit(t, "*", func(call *standin.Call) standin.Then {
				var settings []string
				args := call.Args
				for ; len(args) > 1 && args[0] == "-c"; args = args[2:] {
					settings = append(settings, args[1])
				}
				held.Lock()
				defer held.Unlock()
				told[args[0]] = settings
				return standin.GoOn
			})

			mustWrite(t, here.Store, "change", story, titled("changed"))
			here.mustSync(t)

			for _, command := range []string{"add", "commit", "fetch", "push"} {
				settings, isStarted := told[command]
				if !isStarted || !slices.Contains(settings, "core.fsync=committed,reference") {
					t.Errorf("git %s was told %q (started: %v), want what has to be on the disk", command, settings, isStarted)
				}
				methods := slices.DeleteFunc(slices.Clone(settings), func(setting string) bool { return !strings.HasPrefix(setting, "core.fsyncMethod=") })
				if want := map[bool][]string{true: {"core.fsyncMethod=fsync"}}[onMacOS]; !slices.Equal(methods, want) {
					t.Errorf("git %s was told %q of how to write, want %q", command, methods, want)
				}
			}
		})
	}
}
