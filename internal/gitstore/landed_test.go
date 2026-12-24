package gitstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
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

func (j joinOf) checkMergeIsTold(t *testing.T, h host) {
	t.Helper()
	if !j.conflicts {
		return
	}
	if out := h.Sync(); out.Concluded || len(out.Conflicts) != 1 || out.Conflicts[0] != h.Path(second) {
		t.Errorf("Sync() = %+v, want the conflict told before it is concluded", out)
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

// syncBlockedAt also sees that nothing of the step that failed is left beside its file.
func syncBlockedAt(t *testing.T, h host, file string) (out gitstore.Outcome) {
	t.Helper()
	t.Run("blocked at "+file, func(t *testing.T) {
		free := blockInAJoin(t, h, file)
		out = h.Sync()
		noFileWrittenFor(t, h.root)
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
			test.checkMergeIsTold(t, here)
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
			if !test.withGit {
				test.checkMergeIsTold(t, here)
			}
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

// syncWhileHeld has the person do something while the join waits for a file that another program has open on Windows, which
// stays open.
func syncWhileHeld(t *testing.T, h host, file string, meanwhile func()) (out gitstore.Outcome) {
	t.Helper()
	t.Run("held at "+file, func(t *testing.T) {
		t.Cleanup(system.Pretend(true))
		var once sync.Once
		defer inuse.HoldWhile(filepath.Join(h.root, ".git", file), math.MaxInt, func() { once.Do(meanwhile) })()
		out = h.Sync()
	})
	return out
}

func TestAJoinOnWhichAPersonCommitsWhileItWaitsForAFileStays(t *testing.T) {
	onTop := func(t *testing.T, here host) {
		here.git(t, "commit", "--quiet", "--allow-empty", "--message", "by hand")
	}
	solved := func(t *testing.T, here host) {
		byHand(t, here.root, second, titled("two from laptop"))
		here.git(t, "commit", "--quiet", "--all", "--message", "solved")
	}
	for name, test := range map[string]struct {
		joinOf
		file    string
		commits func(*testing.T, host)
	}{
		"over a join, for the notices":                  {joinOf{renumbers: true}, "xp-notices", onTop},
		"over a join, for what was kept of it":          {joinOf{renumbers: true}, "xp-joining", onTop},
		"a merge that they solve":                       {joinOf{renumbers: true, conflicts: true}, "xp-notices", solved},
		"a merge that they solve, with no branch moved": {joinOf{conflicts: true}, "xp-notices", solved},
	} {
		t.Run(name, func(t *testing.T) {
			here, there := test.hosts(t)

			out := syncWhileHeld(t, here, test.file, func() { test.commits(t, here) })

			if !strings.Contains(out.Reason, "the next command of xp finishes it") {
				t.Errorf("Sync() = %+v, want it to say that the next command finishes the join", out)
			}
			test.checkRecords(t, here)
			mustFinish(t, here)
			test.checkTold(t, untold(t, here))
			test.checkSharedByBoth(t, here, there)
		})
	}
}

func TestAMergeOfThePersonIsNotTakenForTheOneOfAJoin(t *testing.T) {
	join := joinOf{renumbers: true, conflicts: true}
	here, there := join.hosts(t)
	here.git(t, "switch", "--quiet", "--create", "mine", "HEAD~1")
	byHand(t, here.root, second, titled("two of mine"))
	here.git(t, "commit", "--quiet", "--all", "--message", "mine")
	here.git(t, "switch", "--quiet", "main")
	syncBlockedAt(t, here, "MERGE_MSG")
	here.git(t, "reset", "--quiet", "--hard")
	gitWithConflict(t, here, "merge", "mine")

	mustFinish(t, here)

	if at, mine := here.git(t, "rev-parse", "MERGE_HEAD"), here.git(t, "rev-parse", "mine"); at != mine {
		t.Errorf("the merge that is open is of %s, want the one of the person, %s", at, mine)
	}
	byHand(t, here.root, second, titled("two of mine"))
	if out := here.Sync(); len(out.Conflicts) != 1 {
		t.Errorf("Sync() = %+v, want the merge of the person concluded, and the one of the join opened", out)
	}
	join.checkRecords(t, here)
	join.solve(t, here)
	join.checkSharedByBoth(t, here, there)
}

// Such a conflict has no commit that is being merged, and may be of the very same versions.
func TestAConflictOfAnotherCommandOfGitIsNotTakenForTheOneOfAJoin(t *testing.T) {
	join := joinOf{renumbers: true, conflicts: true}
	for _, picked := range []string{"mine", "origin/main"} {
		t.Run(picked, func(t *testing.T) {
			here, there := join.hosts(t)
			here.git(t, "switch", "--quiet", "--create", "mine", "HEAD~1")
			byHand(t, here.root, second, titled("two of mine"))
			here.git(t, "commit", "--quiet", "--all", "--message", "mine")
			here.git(t, "switch", "--quiet", "main")
			syncBlockedAt(t, here, "MERGE_MSG")
			here.git(t, "reset", "--quiet", "--hard")
			gitWithConflict(t, here, "cherry-pick", picked)

			mustFinish(t, here)

			if here.IsMerging() {
				t.Error("a merge is open, want only the conflict of the person")
			}
			byHand(t, here.root, second, titled("two of mine"))
			here.git(t, "commit", "--quiet", "--all", "--message", "picked")
			if out := here.Sync(); len(out.Conflicts) > 0 {
				join.solve(t, here)
			}
			here.mustSync(t)
			there.mustSync(t)
			checkSame(t, here, there)
			join.checkRecords(t, there)
		})
	}
}

func gitWithConflict(t *testing.T, h host, command, commit string) {
	t.Helper()
	git := exec.Command("git", "-c", "user.name=test", "-c", "user.email=test@example.com", command, commit)
	git.Dir = h.root
	if said, err := git.CombinedOutput(); err == nil || h.git(t, "ls-files", "--unmerged") == "" {
		t.Fatalf("git %s %s: %v, %s, want a conflict", command, commit, err, said)
	}
}

func TestAConflictWithNoMarksIsToldBeforeItIsConcludedWhoeverFinishesTheJoin(t *testing.T) {
	for _, renumbers := range []bool{true, false} {
		for _, reads := range []bool{true, false} {
			t.Run(fmt.Sprintf("renumbers %v, read first %v", renumbers, reads), func(t *testing.T) {
				here, there, _ := twoHosts(t)
				there.git(t, "rm", "--quiet", "acme/repo/"+second)
				there.git(t, "commit", "--quiet", "--message", "taken out")
				mustWrite(t, here.Store, "change", second, titled("two from laptop"))
				if renumbers {
					mustWrite(t, there.Store, "create", third, titled("three from desk"))
					mustWrite(t, here.Store, "create", third, titled("three from laptop"))
				}
				there.mustExchange(t)
				// With no other notice, only this file is of a join that a command has still to finish.
				if out := syncBlockedAt(t, here, "xp-joining"); len(out.Conflicts) != 0 || !here.IsMerging() {
					t.Fatalf("Sync() = %+v, want the merge opened and not told", out)
				}
				if reads {
					mustFinish(t, here)
				}

				out := here.Sync()

				if out.Concluded || len(out.Conflicts) != 1 || out.Conflicts[0] != here.Path(second) || !strings.Contains(out.Reason, "story 2 of sample changed here and on another host") {
					t.Errorf("Sync() = %+v, want the conflict told and the merge open", out)
				}
				if out := here.mustSync(t); !out.Concluded {
					t.Errorf("Sync() = %+v, want the merge concluded", out)
				}
				there.mustSync(t)
				checkSame(t, here, there)
			})
		}
	}
}

func TestAConflictThatAPersonMeetsInPlaceOfAJoinThatWasKilledStaysAsItIsAndTellsNothing(t *testing.T) {
	for name, test := range map[string]struct {
		joinOf
		command string
	}{
		"merge, for a join":                     {joinOf{renumbers: true}, "merge"},
		"merge, for a merge to solve":           {joinOf{renumbers: true, conflicts: true}, "merge"},
		"cherry-pick, for a merge to solve":     {joinOf{renumbers: true, conflicts: true}, "cherry-pick"},
		"cherry-pick, for no branch that moves": {joinOf{conflicts: true}, "cherry-pick"},
	} {
		t.Run(name, func(t *testing.T) {
			here, there := test.hosts(t)
			// One commit with what conflicts and what does not, so that the person gets a part of the join.
			byHand(t, there.root, second, titled("two again from desk"))
			byHand(t, there.root, "sample/it01/S009.md", titled("nine from desk"))
			there.git(t, "add", "--all")
			there.git(t, "commit", "--quiet", "--message", "both")
			there.mustSync(t)
			t.Run("killed", func(t *testing.T) {
				gittest.BeforeGit(t, beforeTheBranch, standin.KillTheCaller)
				if err := syncProcess(here, remoteOf(t, here)).Run(); err == nil {
					t.Fatal("the command was not killed")
				}
			})
			here.git(t, "reset", "--quiet", "--hard")
			here.git(t, "clean", "-f", "-d", "--quiet")
			gitWithConflict(t, here, test.command, "origin/main")
			was := here.git(t, "rev-parse", "HEAD") + here.git(t, "status", "--porcelain")

			mustFinish(t, here)

			if told := untold(t, here); len(told.Renumbered)+len(told.Started) != 0 {
				t.Errorf("Untold() = %+v, want nothing of a join that git does not have", told)
			}
			if now := here.git(t, "rev-parse", "HEAD") + here.git(t, "status", "--porcelain"); now != was {
				t.Errorf("git is at %q, want what the person left, %q", now, was)
			}
		})
	}
}

func TestAMergeThatMovesNoBranchAndThatAPersonLeavesIsToldOnlyWhenItIsOpenedAgain(t *testing.T) {
	join := joinOf{conflicts: true}
	here, _ := join.hosts(t)
	syncBlockedAt(t, here, "xp-notices")
	here.git(t, "merge", "--abort")
	here.git(t, "commit", "--quiet", "--allow-empty", "--message", "by hand")

	mustFinish(t, here)

	if told := untold(t, here); len(told.Started) != 0 {
		t.Errorf("Untold() = %+v, want nothing of a join that git does not have", told)
	}
	here.Sync()
	join.checkTold(t, untold(t, here))
}

func TestAJoinWhoseCommitAPersonRewritesWhileItWaitsForAFileStays(t *testing.T) {
	for name, rewrite := range map[string][]string{
		"amended":            {"commit", "--quiet", "--amend", "--no-edit"},
		"rebased":            {"rebase", "--quiet", "origin/main"},
		"left for the other": {"reset", "--quiet", "--hard", "origin/main"},
	} {
		t.Run(name, func(t *testing.T) {
			here, there, _ := twoHosts(t)
			mustWrite(t, there.Store, "change", story, titled("from desk"))
			mustWrite(t, there.Store, "create", third, titled("three from desk"))
			there.mustExchange(t)
			mustWrite(t, here.Store, "change", second, titled("two from laptop"))

			out := syncWhileHeld(t, here, "xp-joining", func() { here.git(t, rewrite...) })

			if !strings.Contains(out.Reason, "the next command of xp finishes it") {
				t.Errorf("Sync() = %+v, want it to say that the next command finishes the join", out)
			}
			checkStatus(t, here.root, "")
			mustFinish(t, here)
			here.mustSync(t)
			there.mustSync(t)
			checkSame(t, here, there)
			for _, h := range []host{here, there} {
				checkContent(t, h.root, story, titled("from desk"))
				checkContent(t, h.root, third, titled("three from desk"))
			}
		})
	}
}

// Git fails to say that it moved the branch, and then whether the join is in it.
func TestAJoinStaysWhenGitCannotSayWhetherItHasIt(t *testing.T) {
	for name, breaks := range map[string]func(t *testing.T, git string){
		"it cannot look for the commit in the branch": func(*testing.T, string) {},
		"it cannot look for the commit at all": func(t *testing.T, _ string) {
			gittest.BeforeGit(t, "cat-file -e", standin.Fail("out of memory\n", 128))
		},
		"it does not start": func(t *testing.T, git string) {
			if err := os.Rename(git, git+"-away"); err != nil {
				t.Error(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			join := joinOf{renumbers: true}
			here, there := join.hosts(t)
			t.Run("failed", func(t *testing.T) {
				git, standIn, moved := gittest.RealGit(t), "", false
				gittest.BeforeGit(t, "merge-base --is-ancestor", func(call *standin.Call) standin.Then {
					if !moved {
						return standin.GoOn
					}
					if standIn == "" {
						standIn = call.Program
						breaks(t, standIn)
					}
					return standin.Fail("out of memory\n", 128)(call)
				})
				gittest.BeforeGit(t, "update-ref -m xp: join HEAD", func(call *standin.Call) standin.Then {
					if said, err := call.Run(git, call.Args...); err != nil {
						t.Errorf("%v: %s", err, said)
					}
					moved = true
					return standin.Fail("refused\n", 1)(call)
				})
				here.Sync()
				if err := os.Rename(standIn+"-away", standIn); err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Fatal(err)
				}
				if err := here.Read(func(fs.FS) error { return nil }); err == nil {
					t.Error("Read() error = nil, want the failure of git")
				}
			})
			join.checkRecords(t, here)

			mustFinish(t, here)

			join.checkTold(t, untold(t, here))
			join.checkSharedByBoth(t, here, there)
		})
	}
}

// Git drops in time what is in no branch.
func TestAJoinThatWasKilledAndThatGitDroppedStopsNoCommand(t *testing.T) {
	here, there := joinOf{renumbers: true}.hosts(t)
	t.Run("killed", func(t *testing.T) {
		gittest.BeforeGit(t, beforeTheBranch, standin.KillTheCaller)
		if err := syncProcess(here, remoteOf(t, here)).Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})
	here.git(t, "reset", "--quiet", "--hard")
	here.git(t, "clean", "-f", "-d", "--quiet")
	here.git(t, "prune", "--expire=now")

	mustFinish(t, here)

	joinOf{renumbers: true}.checkSharedByBoth(t, here, there)
}

func TestTheFilesOfAMergeThatAnotherProgramHasOpenForAMomentOnWindowsAreWaitedFor(t *testing.T) {
	for _, file := range []string{"xp-joining", "MERGE_MSG"} {
		t.Run(file, func(t *testing.T) {
			here, _ := joinOf{conflicts: true}.hosts(t)
			place := filepath.Join(here.root, ".git", file)
			if file == "MERGE_MSG" {
				saves(t, place, "of an earlier merge")()
			}
			t.Cleanup(system.Pretend(true))
			waited := false
			t.Cleanup(inuse.HoldWhile(place, 3, func() { waited = true }))

			if out := here.Sync(); len(out.Conflicts) != 1 || !waited {
				t.Errorf("Sync() = %+v and the file was waited for: %v, want the merge opened after a wait", out, waited)
			}
		})
	}
}
