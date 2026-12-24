package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const (
	second = "sample/it01/S002.md"
	third  = "sample/it01/S003.md"
	fourth = "sample/it01/S004.md"
	// The last that xp asks of git in a join before the branch moves, and, in a merge that moves none, before its files.
	beforeTheBranch = "update-index -q --unmerged"
)

// joinOf is a join in which this host loses the start of the story 1, so that there is something to tell.
type joinOf struct {
	// Both created a story 3, and the commit that gives the one of this host another number moves the branch.
	renumbers bool
	// Both changed the title of the story 2, so the join stops in a merge to solve.
	conflicts bool
}

func (j joinOf) hosts(t *testing.T) (here, there host) {
	t.Helper()
	here, there, _ = twoHosts(t)
	for name, h := range map[string]host{"desk": there, "laptop": here} {
		mustWrite(t, h.Store, "start", story, started(before, name))
		if j.renumbers {
			mustWrite(t, h.Store, "create", third, titled("three from "+name))
		}
		if j.conflicts {
			mustWrite(t, h.Store, "change", second, titled("two from "+name))
		}
	}
	there.mustExchange(t)
	return here, there
}

func (j joinOf) checkRecords(t *testing.T, h host) {
	t.Helper()
	checkContent(t, h.root, story, started(before, "desk"))
	if j.renumbers {
		checkContent(t, h.root, third, titled("three from desk"))
		checkContent(t, h.root, fourth, titled("three from laptop"))
	}
}

// solve is what a person does in the merge, by leaving the title of this host.
func (j joinOf) solve(t *testing.T, h host) {
	t.Helper()
	if j.conflicts {
		byHand(t, h.root, second, titled("two from laptop"))
	}
}

func (j joinOf) checkSharedByBoth(t *testing.T, here, there host) {
	t.Helper()
	here.mustSync(t)
	there.mustSync(t)
	checkSame(t, here, there)
	for _, h := range []host{here, there} {
		j.checkRecords(t, h)
		if j.conflicts {
			checkContent(t, h.root, second, titled("two from laptop"))
		}
	}
}

func (j joinOf) checkTold(t *testing.T, told gitstore.Notices) {
	t.Helper()
	if want := []gitstore.AlreadyStarted{onDesk("story", 1)}; !reflect.DeepEqual(told.Started, want) {
		t.Errorf("told of the starts %+v, want once %+v", told.Started, want)
	}
	if !j.renumbers {
		return
	}
	if len(told.Renumbered) != 1 || told.Renumbered[0].From != 3 || told.Renumbered[0].To != 4 {
		t.Errorf("told of the numbers %+v, want once story 3 as 4", told.Renumbered)
	}
}

// tell is what each command does at its end with what waits to be told.
func tell(t *testing.T, h host, told *gitstore.Notices) {
	t.Helper()
	now := untold(t, h)
	told.Started = append(told.Started, now.Started...)
	told.Renumbered = append(told.Renumbered, now.Renumbered...)
	if err := h.Told(now); err != nil {
		t.Error(err)
	}
}

// blockInAJoin puts a folder where a file of the folder of git is written, or taken away from, as the join gets to the
// branch: it makes the step fail on every system.
func blockInAJoin(t *testing.T, h host, file string) (free func()) {
	t.Helper()
	place, held := filepath.Join(h.root, ".git", file), filepath.Join(h.root, ".git", file, "held")
	gittest.BeforeGit(t, beforeTheBranch, func(*standin.Call) standin.Then {
		if err := os.Rename(place, place+"-aside"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
		if err := os.MkdirAll(held, 0o700); err != nil {
			t.Error(err)
		}
		return standin.GoOn
	})
	return func() {
		t.Helper()
		if _, err := os.Stat(held); err != nil {
			return
		}
		if err := os.RemoveAll(place); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(place+"-aside", place); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
}

func syncBlockedAt(t *testing.T, h host, file string) (out gitstore.Outcome) {
	t.Helper()
	t.Run("blocked at "+file, func(t *testing.T) {
		free := blockInAJoin(t, h, file)
		out = h.Sync()
		free()
	})
	return out
}

func mustFinish(t *testing.T, h host) {
	t.Helper()
	if err := h.Read(func(fs.FS) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.root, ".git/xp-joining")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("what was left of the join is still there: %v", err)
	}
}

func TestAJoinThatFailsAfterTheBranchHasItStaysAndIsFinishedByTheNextCommand(t *testing.T) {
	ordinary, merge, mergeOnTheSameCommit := joinOf{renumbers: true}, joinOf{renumbers: true, conflicts: true}, joinOf{conflicts: true}
	for name, test := range map[string]struct {
		joinOf
		file string
	}{
		"the notices":                                   {ordinary, "xp-notices"},
		"what was kept of the join":                     {ordinary, "xp-joining"},
		"the sides of a merge":                          {merge, "xp-merging"},
		"the message of a merge":                        {merge, "MERGE_MSG"},
		"the mode of a merge":                           {merge, "MERGE_MODE"},
		"the merge":                                     {merge, "MERGE_HEAD"},
		"the notices of a merge":                        {merge, "xp-notices"},
		"what was kept of a merge":                      {merge, "xp-joining"},
		"the notices of a merge that moves no branch":   {mergeOnTheSameCommit, "xp-notices"},
		"what was kept of a merge that moves no branch": {mergeOnTheSameCommit, "xp-joining"},
	} {
		t.Run(name, func(t *testing.T) {
			here, there := test.hosts(t)
			var told gitstore.Notices

			out := syncBlockedAt(t, here, test.file)

			if !strings.Contains(out.Reason, "the next command of xp finishes it") {
				t.Errorf("Sync() = %+v, want it to say that the next command finishes the join", out)
			}
			test.checkRecords(t, here)
			tell(t, here, &told)

			mustFinish(t, here)

			test.checkRecords(t, here)
			if here.IsMerging() != test.conflicts {
				t.Errorf("a merge is open: %v, want %v", !test.conflicts, test.conflicts)
			}
			tell(t, here, &told)
			test.checkTold(t, told)
			test.solve(t, here)
			test.checkSharedByBoth(t, here, there)
		})
	}
}

func TestAJoinWhoseBranchMovedStaysAlsoWhenGitSaysThatItFailed(t *testing.T) {
	join := joinOf{renumbers: true}
	here, there := join.hosts(t)
	t.Run("failed", func(t *testing.T) {
		git := gittest.RealGit(t)
		gittest.BeforeGit(t, "update-ref -m xp: join HEAD", func(call *standin.Call) standin.Then {
			if said, err := call.Run(git, call.Args...); err != nil {
				t.Errorf("%v: %s", err, said)
			}
			return standin.Fail("refused\n", 1)(call)
		})
		if out := here.Sync(); out.Reason != "refused" {
			t.Errorf("Sync() = %+v, want what git said", out)
		}
	})
	join.checkRecords(t, here)

	mustFinish(t, here)

	join.checkTold(t, untold(t, here))
	join.checkSharedByBoth(t, here, there)
}

// Nothing of the other host is in the branch until the merge is open, so there is nothing to go on with.
func TestAMergeThatMovesNoBranchAndCannotBeOpenedLeavesEverythingAsItWas(t *testing.T) {
	join := joinOf{conflicts: true}
	for _, file := range []string{"xp-merging", "MERGE_MSG", "MERGE_MODE", "MERGE_HEAD"} {
		t.Run(file, func(t *testing.T) {
			here, there := join.hosts(t)

			out := syncBlockedAt(t, here, file)

			if out.Reason == "" || here.IsMerging() {
				t.Errorf("Sync() = %+v and a merge is open: %v, want the failure and none", out, here.IsMerging())
			}
			checkContent(t, here.root, story, started(before, "laptop"))
			checkContent(t, here.root, second, titled("two from laptop"))
			checkStatus(t, here.root, "")

			if out := here.Sync(); len(out.Conflicts) != 1 {
				t.Errorf("Sync() = %+v, want the merge opened", out)
			}
			join.checkRecords(t, here)
			join.checkTold(t, untold(t, here))
			join.solve(t, here)
			join.checkSharedByBoth(t, here, there)
		})
	}
}

func TestAMergeThatAPersonSolvesBeforeTheJoinIsFinishedIsNotOpenedAgain(t *testing.T) {
	movesABranch, movesNone := joinOf{renumbers: true, conflicts: true}, joinOf{conflicts: true}
	for name, test := range map[string]struct {
		joinOf
		file    string
		withGit bool
	}{
		"in the folder":                         {movesABranch, "xp-notices", false},
		"in the folder with no branch moved":    {movesNone, "xp-notices", false},
		"in the folder before the merge opened": {movesABranch, "MERGE_MSG", false},
		"with git":                              {movesABranch, "xp-notices", true},
		"with git with no branch moved":         {movesNone, "xp-notices", true},
	} {
		t.Run(name, func(t *testing.T) {
			here, there := test.hosts(t)
			syncBlockedAt(t, here, test.file)
			test.solve(t, here)
			if test.withGit {
				here.git(t, "commit", "--quiet", "--all", "--message", "solved")
			}

			mustFinish(t, here)

			checkContent(t, here.root, second, titled("two from laptop"))
			test.checkTold(t, untold(t, here))
			test.checkSharedByBoth(t, here, there)
		})
	}
}

func TestAMergeThatAPersonLeavesBeforeTheJoinIsFinishedIsNotOpenedAgain(t *testing.T) {
	join := joinOf{renumbers: true, conflicts: true}
	here, there := join.hosts(t)
	syncBlockedAt(t, here, "xp-notices")
	here.git(t, "merge", "--abort")

	mustFinish(t, here)

	if here.IsMerging() {
		t.Error("the merge that the person left is open again")
	}
	checkContent(t, here.root, fourth, titled("three from laptop"))
	checkStatus(t, here.root, "")
	if told := untold(t, here); len(told.Renumbered) != 1 {
		t.Errorf("Untold() = %+v, want the number that stayed changed", told)
	}
	if out := here.Sync(); len(out.Conflicts) != 1 {
		t.Errorf("Sync() = %+v, want the merge opened", out)
	}
	join.solve(t, here)
	join.checkSharedByBoth(t, here, there)
}

func TestWhatAPersonTakesBackBeforeTheJoinIsFinishedIsAChangeOfTheirs(t *testing.T) {
	here, there := joinOf{renumbers: true}.hosts(t)
	syncBlockedAt(t, here, "xp-notices")
	byHand(t, here.root, story, started(before, "laptop"))

	mustFinish(t, here)

	checkContent(t, here.root, story, started(before, "laptop"))
	here.mustSync(t)
	there.mustSync(t)
	checkContent(t, there.root, story, started(before, "laptop"))
	checkContent(t, there.root, third, titled("three from desk"))
}
