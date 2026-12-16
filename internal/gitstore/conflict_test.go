package gitstore_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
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
	beforeGit(t, "fetch", "touch "+called)
	mustWrite(t, here.Store, "create", "sample/it01/S003.md", titled("goes on"))

	checkSays(t, here.Exchange(), 2, "story 1 of sample", "run xp sync")

	if _, err := os.Stat(called); err == nil {
		t.Error("the command went to the network for a conflict that only a person solves")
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
			beforeGit(t, at, "test -n \"$GIT_INDEX_FILE\" || { kill -9 $PPID; exit 1; }")
			if err := syncProcess(here, remote).Run(); err == nil {
				t.Fatal("the command was not killed")
			}
		})

		checkSays(t, here.Exchange(), 1, "a merge of the records is open")

		checkStatus(t, here.root, "UU acme/repo/"+story+"\nM  acme/repo/sample/it01/S002.md\n")
		byHand(t, here.root, story, before)
		here.mustSync(t)
		there.mustSync(t)
		checkSame(t, here, there)
	}
}
