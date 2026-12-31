package core_test

import (
	"math"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestWhatStaysHeldOfANewSpikeAfterALostRaceIsNamedAndTheSpikeIsNotMadeAgain(t *testing.T) {
	succeeds := func(*standin.Call) standin.Then { return standin.GoOn }
	for name, test := range map[string]struct {
		held   string
		next   standin.Play
		spikes int
	}{
		"its folder, and another attempt would fail":    {"sample/spikes/K001", standin.Fail("fatal: disk full\n", 1), 0},
		"its folder, and another attempt would succeed": {"sample/spikes/K001", succeeds, 0},
		"its file": {"sample/spikes/K001/README.md", succeeds, 1},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			held := pathOf(test.held)
			t.Cleanup(system.Pretend(true))
			release := inuse.Hold(held, math.MaxInt)
			t.Cleanup(release)
			var lost atomic.Bool
			gittest.BeforeGit(t, "commit --quiet --only", func(call *standin.Call) standin.Then {
				if lost.Swap(true) {
					release()
					return test.next(call)
				}
				return standin.Fail("fatal: cannot lock ref 'HEAD': is at 1 but expected 2\n", 1)(call)
			})

			_, err := workspace.CreateSpike(core.NewItem{Iteration: "it01", Title: "Is it fast?", Uncertainties: "- Does it?", TimeBox: "2h"})

			checkRefused(t, "CreateSpike()", err, "cannot lock ref", held+" is in use by another program")
			if spikes, err := filepath.Glob(pathOf("sample/spikes/K*/README.md")); err != nil || len(spikes) != test.spikes {
				t.Errorf("spikes = %v (%v), want %d", spikes, err, test.spikes)
			}
		})
	}
}
