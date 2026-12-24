package core_test

import (
	"math"
	"sync/atomic"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestTheFolderOfANewSpikeThatStaysHeldAfterALostRaceIsNamedWhateverTheNextAttemptWouldDo(t *testing.T) {
	for name, next := range map[string]standin.Play{
		"fail":    standin.Fail("fatal: disk full\n", 1),
		"succeed": func(*standin.Call) standin.Then { return standin.GoOn },
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			folder := pathOf("sample/it01/K001")
			t.Cleanup(system.Pretend(true))
			release := inuse.Hold(folder, math.MaxInt)
			t.Cleanup(release)
			var lost atomic.Bool
			gittest.BeforeGit(t, "commit --quiet --only", func(call *standin.Call) standin.Then {
				if lost.Swap(true) {
					release()
					return next(call)
				}
				return standin.Fail("fatal: cannot lock ref 'HEAD': is at 1 but expected 2\n", 1)(call)
			})

			_, err := workspace.CreateSpike(core.NewItem{Iteration: "it01", Title: "Is it fast?", Uncertainties: "- Does it?", TimeBox: "2h"})

			checkRefused(t, "CreateSpike()", err, "cannot lock ref", folder+" is in use by another program")
		})
	}
}
