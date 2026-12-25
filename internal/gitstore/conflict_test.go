package gitstore_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// Both changed the title of the story 1, and each a thing of its own.
func inConflict(t *testing.T) (here, there host) {
	t.Helper()
	here, there, _ = twoHosts(t)
	mustWrite(t, there.Store, "change", story, dated("there", "pending", "2026-01-02", "a"))
	mustWrite(t, there.Store, "change", "sample/it01/S002.md", titled("two from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "change", story, dated("here", "pending", "2026-01-01", "a"))
	return here, there
}

func TestAConflictChangesNothingHereAndWritesGoOn(t *testing.T) {
	here, _ := inConflict(t)
	for n := range 2 {
		checkSays(t, here.Exchange(), n+1, "story 1 of sample changed here and on another host", "run xp sync")
		checkContent(t, here.root, story, dated("here", "pending", "2026-01-01", "a"))
		checkContent(t, here.root, "sample/it01/S002.md", titled("b"))
		checkStatus(t, here.root, "")
		mustWrite(t, here.Store, "create", fmt.Sprintf("sample/it01/S%03d.md", n+3), titled("goes on"))
	}
}

func TestAConflictIsNotLookedForOnTheNetworkByEachCommand(t *testing.T) {
	here, _ := inConflict(t)
	here.Exchange()
	gitstore.FetchRecently(t)
	called := filepath.Join(t.TempDir(), "called")
	gittest.BeforeGit(t, "fetch", standin.Touch(called))
	mustWrite(t, here.Store, "create", "sample/it01/S003.md", titled("goes on"))

	checkSays(t, here.Exchange(), 2, "story 1 of sample", "run xp sync")

	if _, err := os.Stat(called); err == nil {
		t.Error("the command went to the network for a conflict that only a person solves")
	}
}

func TestWhileAConflictWaitsOnlyOneCommandWaitsForARemoteThatHangsAndEachTellsOfTheConflict(t *testing.T) {
	here, _ := inConflict(t)
	here.Exchange()
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	fetches := countFetches(t, hang)

	for range 3 {
		checkSays(t, here.ExchangeNow(), 1, "story 1 of sample changed here and on another host", "run xp sync to solve it")
	}

	if fetches.Load() != 1 {
		t.Errorf("they went to the remote %d times, want 1", fetches.Load())
	}
	if out := here.Sync(); fetches.Load() != 2 || len(out.Conflicts) != 1 {
		t.Errorf("Sync() = %+v after %d fetches in all, want it to go to the remote at once and open the merge", out, fetches.Load())
	}
}

func TestAPauseGoesOnAfterACommandThatThePersonKeptFromLookingAtWhatIsHere(t *testing.T) {
	here, _ := inConflict(t)
	here.Exchange()
	_, end := aGitAtWorkIn(t, here.root)
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	fetches := countFetches(t, hang)
	checkSays(t, here.ExchangeNow(), 1, "story 1 of sample")
	ends := pauseEnds(t, here)
	gitstore.WaitForGitOnly(t, 100*time.Millisecond)
	ofTheirCommit := filepath.Join(here.root, ".git", "index.lock")
	leaveLock(t, ofTheirCommit, time.Minute)
	checkSays(t, here.ExchangeNow(), 1, "index.lock")
	end()
	if err := os.Remove(ofTheirCommit); err != nil {
		t.Fatal(err)
	}

	checkSays(t, here.ExchangeNow(), 1, "story 1 of sample", "run xp sync to solve it")

	if now := pauseEnds(t, here); fetches.Load() != 1 || now != ends {
		t.Errorf("they went to the remote %d times, and the pause ends at %s, want once and %s", fetches.Load(), now, ends)
	}
}

func TestASyncThatIsRefusedBeforeItAsksTheRemoteLeavesThePauseAsItIs(t *testing.T) {
	for name, test := range map[string]struct {
		openAMerge   func(t *testing.T, here host)
		onceItIsLeft string
	}{
		"that began with a conflict": {func(t *testing.T, here host) {
			checkSays(t, here.Sync(), 1, "a merge was opened")
		}, "story 1 of sample"},
		"that began with nothing to correct": {func(t *testing.T, here host) {
			checkSays(t, here.ExchangeNow(), 1, "the remote did not answer in 2s")
			if err := exec.Command("git", "-C", here.root, "-c", "user.name=test", "-c", "user.email=test@example.com", "merge", "from-there").Run(); err == nil {
				t.Fatal("the merge of the person has no conflict")
			}
		}, "the remote did not answer in 2s"},
	} {
		t.Run(name, func(t *testing.T) {
			here, there := inConflict(t)
			here.git(t, "fetch", there.root, "HEAD:from-there")
			if test.onceItIsLeft == "story 1 of sample" {
				here.Exchange()
			}
			gitstore.NetworkTakesOnly(t, 2*time.Second)
			fetches := countFetches(t, hang)
			test.openAMerge(t, here)
			ends := pauseEnds(t, here)

			checkSays(t, here.Sync(), 1, "S001.md")
			checkSays(t, here.ExchangeNow(), 1, "a merge of the records is open")
			here.git(t, "merge", "--abort")
			checkSays(t, here.ExchangeNow(), 1, test.onceItIsLeft)

			if now := pauseEnds(t, here); fetches.Load() != 1 || now != ends {
				t.Errorf("they went to the remote %d times, and the pause ends at %s, want once and %s", fetches.Load(), now, ends)
			}
		})
	}
}

func TestInAPauseACommandThatFindsAnotherAtItsPlaceTellsAtOnceWhyTheRemoteIsLeftAlone(t *testing.T) {
	here, _ := inConflict(t)
	here.Exchange()
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	countFetches(t, hang)
	checkSays(t, here.ExchangeNow(), 1, "story 1 of sample")
	const limit = 20 * time.Second
	gitstore.WaitForALockOnly(t, limit)
	defer hold(t, here, "xp-network")()
	started := time.Now()

	for _, out := range []gitstore.Outcome{here.Exchange(), here.ExchangeNow()} {
		checkSays(t, out, 1, "the remote did not answer in 2s")
		if out.Held != nil {
			t.Errorf("a change that needs the remote is refused with %v, want it to go on without it", out.Held)
		}
	}

	if took := time.Since(started); took >= limit {
		t.Errorf("they took %v, want no wait for the other command", took)
	}
}

func TestInAPauseAMergeThatThePersonEndedByHandIsToldOfNoMore(t *testing.T) {
	for name, ended := range map[string]struct {
		by   func(t *testing.T, here host)
		says string
	}{
		"left": {func(t *testing.T, here host) { here.git(t, "merge", "--abort") }, "so nothing arrives and nothing is sent; run xp sync to solve it"},
		"committed": {func(t *testing.T, here host) {
			byHand(t, here.root, story, dated("both", "pending", "2026-01-02", "a"))
			here.git(t, "commit", "--quiet", "--all", "--message", "both")
		}, "the remote did not answer in 2s"},
	} {
		t.Run(name, func(t *testing.T) {
			here, _ := inConflict(t)
			here.Exchange()
			gitstore.NetworkTakesOnly(t, 2*time.Second)
			fetches := countFetches(t, hang)
			checkSays(t, here.Sync(), 1, "a merge was opened")

			ended.by(t, here)

			for _, out := range []gitstore.Outcome{here.Exchange(), here.ExchangeNow()} {
				checkSays(t, out, here.ahead(t), ended.says)
			}
			if fetches.Load() != 1 {
				t.Errorf("they went to the remote %d times, want 1", fetches.Load())
			}
		})
	}
}

func TestAConflictPausesNothingWhenTheRemoteAnsweredOrMadeNobodyWait(t *testing.T) {
	for name, play := range map[string]standin.Play{
		"a fetch that was slow and arrived": standin.Take(2 * time.Second),
		"a remote that fails at once":       standin.Fail("fatal: no route to the remote", 128),
	} {
		t.Run(name, func(t *testing.T) {
			here, _ := inConflict(t)
			here.Exchange()
			gitstore.SlowAfter(t, 2*time.Second)
			fetches := countFetches(t, play)

			for range 2 {
				checkSays(t, here.ExchangeNow(), 1, "story 1 of sample", "run xp sync to solve it")
			}

			if fetches.Load() != 2 {
				t.Errorf("they went to the remote %d times, want 2", fetches.Load())
			}
		})
	}
}

func TestSyncOpensAMergeAndConcludesItWhenNoMarkIsLeft(t *testing.T) {
	here, there := inConflict(t)
	file := filepath.Join(here.root, "acme/repo", story)

	out := here.Sync()

	checkSays(t, out, 1, "story 1 of sample", "run xp sync again", "git merge --abort")
	if len(out.Conflicts) != 1 || out.Conflicts[0] != file {
		t.Errorf("conflicts = %v, want %s", out.Conflicts, file)
	}
	// Only the title conflicts: the date is the later one.
	marked := "---\n<<<<<<< this host\ntitle: here\n=======\ntitle: there\n>>>>>>> another host\n" +
		strings.TrimPrefix(dated("", "pending", "2026-01-02", "a"), "---\ntitle: \n")
	checkContent(t, here.root, story, marked)
	checkContent(t, here.root, "sample/it01/S002.md", titled("two from there"))
	checkStatus(t, here.root, "UU acme/repo/"+story+"\nM  acme/repo/sample/it01/S002.md\n")

	if err := write(here.Store, "refused", story, before); err == nil || !strings.Contains(err.Error(), "run xp sync") || !strings.Contains(err.Error(), file) {
		t.Errorf("Write() while the merge is open = %v, want it to say how to go on", err)
	}
	checkSays(t, here.Exchange(), 1, "a merge of the records is open", "run xp sync")
	checkSays(t, here.Sync(), 1, file+" still has the marks of the conflict", "run xp sync again")
	here.git(t, "add", "--all")
	checkSays(t, here.Sync(), 1, file+" still has the marks of the conflict")
	byHand(t, here.root, story, strings.Replace(marked, "<<<<<<< this host\ntitle: here\n=======\n", "", 1))
	checkSays(t, here.Sync(), 1, "still has the marks")
	byHand(t, here.root, story, dated("", "pending", "2026-01-02", "a"))
	checkSays(t, here.Sync(), 1, file+`:2: the field "title" is empty`)

	byHand(t, here.root, story, dated("both", "pending", "2026-01-02", "a"))
	if out := here.mustSync(t); !out.Concluded || out.Sent != 2 {
		t.Errorf("Sync() = %+v, want the merge concluded and sent", out)
	}
	there.mustExchange(t)
	checkSame(t, here, there)
	checkContent(t, there.root, story, dated("both", "pending", "2026-01-02", "a"))
}

func TestAMergeThatIsLeftPutsEverythingAsItWas(t *testing.T) {
	here, there := inConflict(t)
	mustWrite(t, there.Store, "create", "sample/it01/S003.md", titled("from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create", "sample/it01/S003.md", titled("from here"))
	if out := here.Sync(); len(out.Conflicts) != 1 || len(out.Renumbered) != 1 {
		t.Fatalf("Sync() = %+v, want a merge with one conflict and one new number", out)
	}

	here.git(t, "merge", "--abort")

	checkStatus(t, here.root, "")
	checkContent(t, here.root, story, dated("here", "pending", "2026-01-01", "a"))
	checkContent(t, here.root, "sample/it01/S002.md", titled("b"))
	checkContent(t, here.root, "sample/it01/S004.md", titled("from here"))
	mustWrite(t, here.Store, "goes on", "sample/it01/S005.md", titled("goes on"))
	checkSays(t, here.Exchange(), 4, "story 1 of sample changed here and on another host", "run xp sync to solve it")

	// Solved as any conflict of git, by hand.
	here.Sync()
	byHand(t, here.root, story, dated("by hand", "pending", "2026-01-02", "a"))
	here.git(t, "commit", "--quiet", "--all", "--message", "solved")
	here.mustExchange(t)
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestWhatWasTakenOutOfTheRemoteWhileAMergeWasOpenIsNotPutBack(t *testing.T) {
	here, there := inConflict(t)
	gitstore.FetchRecently(t)
	here.Sync()
	there.git(t, "push", "--quiet", "--force", "origin", "HEAD~2:main")
	here.git(t, "fetch", "--quiet", "origin")
	byHand(t, here.root, story, before)
	here.git(t, "commit", "--quiet", "--all", "--message", "solved")

	checkSays(t, here.Exchange(), here.ahead(t), "was rewritten")
}

func TestARecordThatTellsOfMarksIsNotTakenForAConflict(t *testing.T) {
	here, there := inConflict(t)
	about := before + "\n```\n<<<<<<< this host\n=======\n>>>>>>> another host\n```\n"
	mustWrite(t, there.Store, "create", "sample/it01/S003.md", about)
	there.mustExchange(t)
	here.Sync()
	byHand(t, here.root, story, before)

	here.mustSync(t)

	checkContent(t, here.root, "sample/it01/S003.md", about)
}

// Git makes the marks longer when the file has another name on each side, and when it joins what was
// joined before.
func TestNoMarkOfAnyLengthIsLeftInTheFilesOfTheMerge(t *testing.T) {
	here, there := inConflict(t)
	here.Sync()
	file := filepath.Join(here.root, "acme/repo", story)
	text := dated("both", "pending", "2026-01-02", "a")
	for _, mark := range []string{"<<<<<<<< this host:S001.md", ">>>>>>>>> another host", "||||||||", "========", "<<<<<<<", ">>>>>>>\r", "======="} {
		byHand(t, here.root, story, text+mark+"\n")
		for _, added := range []bool{false, true} {
			if added {
				here.git(t, "add", "--all")
			}
			if out := here.Sync(); !strings.Contains(out.Reason, file+" still has the marks of the conflict") {
				t.Fatalf("Sync() with %q, added %v, = %+v, want it refused", mark, added, out)
			}
		}
	}
	// This one had no conflict, and the person writes in it meanwhile.
	heading := titled("two") + "\nA heading\n=======\n\n========\n"
	byHand(t, here.root, "sample/it01/S002.md", heading+"<<<<<<<< this host\n")
	byHand(t, here.root, story, text+"\n> quoted\n>>>>>>>not a mark\n")
	checkSays(t, here.Sync(), 1, "S002.md still has the marks of the conflict")
	byHand(t, here.root, "sample/it01/S002.md", heading)

	here.mustSync(t)

	there.mustSync(t)
	checkContent(t, there.root, "sample/it01/S002.md", heading)
}

func TestAFileTakenOutOnOneSideAndChangedOnTheOtherIsSolvedByWhatIsInTheFolder(t *testing.T) {
	for _, kept := range []bool{true, false} {
		here, there, _ := twoHosts(t)
		there.remove(t, story)
		there.mustSync(t)
		mustWrite(t, here.Store, "change", story, dated("x", "pending", "2026-01-01", "changed"))
		if out := here.Sync(); len(out.Conflicts) != 1 {
			t.Fatalf("Sync() = %+v, want a conflict", out)
		}
		if !kept {
			here.remove(t, story)
		}

		here.mustSync(t)
		there.mustSync(t)

		checkSame(t, here, there)
		if there.has(story) != kept {
			t.Errorf("the story is there: %v, want %v", !kept, kept)
		}
	}
}

func TestAnOpenMergeKilledHalfWayIsOpenedByTheNextCommand(t *testing.T) {
	for _, at := range []string{"read-tree -i -m", "update-index -z", "update-index -q --unmerged"} {
		here, there := inConflict(t)
		remote := strings.TrimSpace(here.git(t, "remote", "get-url", "origin"))
		t.Run("killed at "+at, func(t *testing.T) {
			gittest.BeforeGit(t, at, func(call *standin.Call) standin.Then {
				if call.Getenv("GIT_INDEX_FILE") != "" {
					return standin.GoOn
				}
				return standin.KillTheCaller(call)
			})
			if err := syncProcess(here, remote).Run(); err == nil {
				t.Fatal("the command was not killed")
			}
		})

		checkSays(t, here.Exchange(), 1, "a merge of the records is open")

		checkStatus(t, here.root, "UU acme/repo/"+story+"\nM  acme/repo/sample/it01/S002.md\n")
		if out := here.Sync(); len(out.Conflicts) != 1 {
			t.Errorf("Sync() = %+v, want the conflict that the killed command did not tell", out)
		}
		byHand(t, here.root, story, before)
		here.mustSync(t)
		there.mustSync(t)
		checkSame(t, here, there)
	}
}

// They have the iterations 1 and 2, and in the first the story 1 and the spike 3, which has code.
func withTwoIterations(t *testing.T) (here, there host) {
	t.Helper()
	here, there, _ = twoHosts(t)
	mustWrite(t, here.Store, "create", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	mustWrite(t, here.Store, "create", "sample/it01/K003/README.md", spikeText)
	byHand(t, here.root, "sample/it01/K003/code/main.go", "package main\n\nfunc main() {}\n")
	mustWrite(t, here.Store, "change", story, dated("a", "pending", "2026-01-01", "a"))
	here.mustSync(t)
	there.mustSync(t)
	return here, there
}

func (h host) move(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(h.Path("sample", from), h.Path("sample", to)); err != nil {
		t.Fatal(err)
	}
}

// The new story says what the old one said, and the old one says another thing: by what they say, git
// would take one for the other.
func TestWhatIsWrittenInAnItemNeverGoesToAnotherThatIsAlike(t *testing.T) {
	here, there := withTwoIterations(t)
	here.move(t, "it01/S001.md", "it02/S001.md")
	byHand(t, here.root, "sample/it02/S001.md", dated("another", "in_progress", "2026-01-02", "all that it says is new\n\nand long"))
	byHand(t, here.root, "sample/it01/S004.md", dated("a", "pending", "2026-01-02", "a"))
	mustWrite(t, there.Store, "note", story, dated("a", "pending", "2026-01-03", "a")+"\n## Notes\n\nof the story 1\n")
	here.mustSync(t)

	there.mustSync(t)
	here.mustSync(t)

	checkSame(t, here, there)
	checkContent(t, here.root, "sample/it02/S001.md", dated("another", "in_progress", "2026-01-03", "all that it says is new\n\nand long")+"\n## Notes\n\nof the story 1\n")
	checkContent(t, here.root, "sample/it01/S004.md", dated("a", "pending", "2026-01-02", "a"))
	if here.has(story) {
		t.Error("the story 1 is also in its old place")
	}
}

func TestTheCodeBesideASpikeFollowsItAndIsJoinedThere(t *testing.T) {
	here, there := withTwoIterations(t)
	here.move(t, "it01/K003", "it02/K003")
	byHand(t, there.root, "sample/it01/K003/code/main.go", "package main\n\nfunc main() { run() }\n")
	byHand(t, there.root, "sample/it01/K003/code/run.go", "package main\n")
	there.mustSync(t)

	here.mustSync(t)
	there.mustSync(t)

	checkSame(t, here, there)
	checkContent(t, there.root, "sample/it02/K003/code/main.go", "package main\n\nfunc main() { run() }\n")
	checkContent(t, there.root, "sample/it02/K003/code/run.go", "package main\n")
	if there.has("sample/it01/K003") {
		t.Error("the spike is also in its old place")
	}
}

func TestFieldsBesideEachOtherChangedOnEachSideJoin(t *testing.T) {
	here, there := withTwoIterations(t)
	mustWrite(t, here.Store, "status", story, dated("a", "in_progress", "2026-01-02", "a"))
	mustWrite(t, there.Store, "priority", story, strings.Replace(dated("a", "pending", "2026-01-03", "a"), "priority: high", "priority: low", 1))
	here.mustSync(t)

	there.mustSync(t)

	checkContent(t, there.root, story, strings.Replace(dated("a", "in_progress", "2026-01-03", "a"), "priority: high", "priority: low", 1))
}

func TestAnItemThatEachSideMovedToAnotherPlaceIsLeftInOneByThePerson(t *testing.T) {
	const two, three = "sample/it02/K003/", "sample/it03/K003/"
	for _, left := range []string{two, three} {
		here, there := withTwoIterations(t)
		mustWrite(t, here.Store, "create", "sample/it03/iteration.md", "---\ntitle: c\nstatus: open\n---\n")
		here.mustSync(t)
		there.mustSync(t)
		here.move(t, "it01/K003", "it02/K003")
		there.move(t, "it01/K003", "it03/K003")
		byHand(t, there.root, three+"code/main.go", "package main\n")
		there.mustSync(t)
		says := "spike 3 of sample (each moved it to another iteration, so take it out of one of the two)"
		checkSays(t, here.Exchange(), 1, says, "run xp sync to solve it")
		checkSays(t, here.Sync(), 1, says)
		here.git(t, "merge", "--abort")
		checkStatus(t, here.root, "")
		if here.has(three) || !here.has(two) {
			t.Error("the merge that was left did not put the spike back where it was")
		}
		checkSays(t, here.Sync(), 1, says)
		checkSays(t, here.Sync(), 1, "the number 3 is also the number of")
		for _, place := range []string{two, three} {
			checkContent(t, here.root, place+"README.md", spikeText)
			checkContent(t, here.root, place+"code/main.go", "package main\n")
		}

		if err := os.RemoveAll(here.Path(map[string]string{two: three, three: two}[left])); err != nil {
			t.Fatal(err)
		}
		here.mustSync(t)
		there.mustSync(t)

		checkSame(t, here, there)
		if there.has(two) != (left == two) || there.has(three) != (left == three) {
			t.Errorf("the spike is in 2: %v, and in 3: %v, want it only in %s", there.has(two), there.has(three), left)
		}
		checkContent(t, there.root, left+"code/main.go", "package main\n")
	}
}

func TestAnItemThatTwoIterationsHoldIsNotPutOverItsCopy(t *testing.T) {
	here, there := withTwoIterations(t)
	copied := dated("copied", "pending", "2026-01-01", "by hand")
	byHand(t, here.root, "sample/it02/S001.md", copied)
	here.git(t, "add", "--all")
	here.git(t, "commit", "--quiet", "--message", "a copy")
	mustWrite(t, there.Store, "change", story, dated("from there", "pending", "2026-01-01", "a"))
	there.mustSync(t)

	here.mustSync(t)

	checkContent(t, here.root, "sample/it02/S001.md", copied)
	checkContent(t, here.root, story, dated("from there", "pending", "2026-01-01", "a"))
}

func TestWhatIsAFileOnOneHostAndAFolderOnAnotherSaysWhatToDo(t *testing.T) {
	here, there, _ := twoHosts(t)
	for place, h := range map[string]host{"notes": here, "notes/one.txt": there} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(h.root, place)), 0o700), os.WriteFile(filepath.Join(h.root, place), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
		h.git(t, "add", "--all")
		h.git(t, "commit", "--quiet", "--message", "mine")
	}
	there.mustSync(t)
	checkSays(t, here.Sync(), 1, "notes is a file on one host and a folder on another")

	here.git(t, "mv", "notes", "notes.txt")
	here.git(t, "commit", "--quiet", "--message", "another name")
	here.mustSync(t)
	there.mustSync(t)
	checkSame(t, here, there)
}

// By the lines alone, git puts the alternative that was refused among the criteria, with no conflict.
func TestWhatOneRemovedAndTheOtherChangedIsAConflictWhateverTheLinesSay(t *testing.T) {
	text := func(priority, criteria, refused string) string {
		return "---\ntitle: a\nstatus: pending\n" + priority + "created_at: 2026-01-01\nupdated_at: 2026-01-01\n---\n\n## Acceptance criteria\n\n- It opens.\n" + criteria + refused + "\n## Decisions\n\nNone.\n"
	}
	const priority, refused = "priority: high\n", "\n## Refused\n\nA password.\n"
	for name, test := range map[string]struct{ here, there, shows string }{
		"a section":                          {text(priority, "", refused+"A link by e-mail.\n"), text(priority, "- It closes.\n", ""), refused + "A link by e-mail.\n"},
		"a section with more only before it": {text(priority, "", "\n## Refused\n\nMore.\nA password.\n"), text(priority, "", ""), "More.\nA password.\n"},
		"a field":                            {text("priority: low\n", "", refused), text("", "", refused), "priority: low\n"},
		"a new section on each side":         {text(priority, "", refused) + "\n## Notes\n\nmine\n", text(priority, "\n## Notes\n\ntheirs\n", refused), "mine\n"},
		"a new one with more on one side":    {text(priority, "", refused) + "\n## Notes\n\nboth\nmine\n", text(priority, "\n## Notes\n\nboth\n", refused), "mine\n"},
	} {
		t.Run(name, func(t *testing.T) {
			here, there, _ := twoHosts(t)
			mustWrite(t, here.Store, "change", story, text(priority, "", refused))
			here.mustExchange(t)
			there.mustExchange(t)
			mustWrite(t, there.Store, "change", story, test.there)
			there.mustSync(t)
			mustWrite(t, here.Store, "change", story, test.here)

			out := here.Sync()

			content := contentOf(t, here.Path(story))
			_, marked, _ := strings.Cut(content, "<<<<<<< this host\n")
			mine, _, _ := strings.Cut(marked, "=======\n")
			if len(out.Conflicts) != 1 || !strings.HasSuffix(mine, test.shows) {
				t.Errorf("Sync() = %+v, and the file is\n%s\nwant %q of this host between marks", out, content, test.shows)
			}
		})
	}
}

// Each copy is as good as the other to take what came, so the person tells.
func TestAnItemMovedToTwoIterationsTakesInNoneWhatAnotherHostChanged(t *testing.T) {
	here, there := withTwoIterations(t)
	mustWrite(t, here.Store, "create", "sample/it03/iteration.md", "---\ntitle: c\nstatus: open\n---\n")
	content := contentOf(t, here.Path(story))
	here.move(t, "it01/S001.md", "it02/S001.md")
	byHand(t, here.root, "sample/it03/S001.md", content)
	here.git(t, "add", "--all")
	here.git(t, "commit", "--quiet", "--message", "two copies")
	mustWrite(t, there.Store, "change", story, dated("from there", "pending", "2026-01-01", "a"))
	there.mustSync(t)

	out := here.Sync()

	if len(out.Conflicts) != 1 || out.Conflicts[0] != here.Path(story) {
		t.Errorf("Sync() = %+v, want a conflict in the place that the item left", out)
	}
	checkContent(t, here.root, "sample/it02/S001.md", content)
	checkContent(t, here.root, "sample/it03/S001.md", content)
}

func TestAFileMadeExecutableOnOneSideAndChangedOnBothIsExecutable(t *testing.T) {
	const script = "sample/it01/K003/run.sh"
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		for _, executableHere := range []bool{true, false} {
			here, there := withTwoIterations(t)
			asOnTheSystem(t, here.root)
			asOnTheSystem(t, there.root)
			byHand(t, here.root, script, "one\ntwo\nthree\n")
			here.mustSync(t)
			there.mustSync(t)
			byHand(t, here.root, script, "1\ntwo\nthree\n")
			byHand(t, there.root, script, "one\ntwo\n3\n")
			writeMode(t, map[bool]host{true: here, false: there}[executableHere].Store, "executable", script, true)
			there.mustSync(t)

			here.mustSync(t)

			checkContent(t, here.root, script, "1\ntwo\n3\n")
			if info, err := os.Stat(here.Path(script)); !system.Windows() && (err != nil || info.Mode().Perm()&0o100 == 0) {
				t.Errorf("made executable here %v: the file is %v (%v), want it executable", executableHere, info.Mode(), err)
			}
			if mode := modeInGit(t, here.root, script); mode != "100755" {
				t.Errorf("made executable here %v: the mode in git is %s", executableHere, mode)
			}
			checkStatus(t, here.root, "")
		}
	})
}
