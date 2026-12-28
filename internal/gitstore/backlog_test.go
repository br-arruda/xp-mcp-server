package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const unplanned = "sample/backlog/S001.md"

func moveItem(store gitstore.Store, message, from, to string) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, err := fs.ReadFile(tree, from)
		return gitstore.Change{Message: message, Moves: []records.Move{{From: from, To: to}}, Model: records.ModelMark{Version: 5}}, err
	}, noAnswer)
}

func TestTheFirstItemThatGoesToTheBacklogCreatesItsFolder(t *testing.T) {
	store, root := sample(t)

	// No command takes this message, and it is given only after the file was moved.
	if err := moveItem(store, "a\x00b", story, unplanned); err == nil {
		t.Error("Write() error = nil, want the failure of git")
	}
	checkContent(t, root, story, before)
	checkStatus(t, root, "")
	if _, err := os.Stat(store.Path("sample/backlog")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the backlog: %v, want none", err)
	}

	if err := moveItem(store, "move", story, unplanned); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkContent(t, root, unplanned, before)
	checkCommits(t, root, "move A "+unplanned+" D "+story+" A "+records.ModelFile)
	checkModel(t, root, "5\n")
}

func TestAnItemPutInTheBacklogByHandIsCommittedAsAnyOther(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, "sample/backlog/S002.md", "---\ntitle: a\nstatus: pending\n---\n")
	byHand(t, root, "sample/backlog/S003.md", "---\ntitle: a\nstatus: urgent\n---\n")

	mustWrite(t, store, "another", "sample/it01/S004.md", before)

	checkCommits(t, root, "another A sample/it01/S004.md", "sample backlog: S002 changed by hand A sample/backlog/S002.md A "+records.ModelFile)
	checkModel(t, root, "5\n")
	checkStatus(t, root, "?? acme/repo/sample/backlog/S003.md\n")
}

func TestMoveProcess(t *testing.T) {
	root := os.Getenv("GITSTORE_TEST_MOVE")
	if root == "" {
		t.Skip("run only by the test that needs another process")
	}
	_ = moveItem(gitstore.New(root, "acme/repo", ""), "move", story, unplanned)
}

func TestAMoveToTheBacklogThatIsKilledIsFinishedByTheNextWrite(t *testing.T) {
	store, root := sample(t)
	t.Run("killed", func(t *testing.T) {
		gittest.BeforeGit(t, "commit --quiet --only", standin.KillTheCaller)
		process := exec.Command(os.Args[0], "-test.run=^TestMoveProcess$")
		process.Env = append(os.Environ(), "GITSTORE_TEST_MOVE="+root)
		if err := process.Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})
	checkContent(t, root, unplanned, before)

	mustWrite(t, store, "another", "sample/it01/S002.md", titled("b"))

	checkContent(t, root, unplanned, before)
	checkStatus(t, root, "")
	checkModel(t, root, "5\n")
	if _, err := os.Stat(store.Path(story)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the item in its old place: %v, want none", err)
	}
}

func TestAnItemThatOneHostTakesToTheBacklogOrOutOfItHasWhatTheOtherWroteInIt(t *testing.T) {
	here, there := withTwoIterations(t)
	if err := os.Mkdir(here.Path("sample/backlog"), 0o700); err != nil {
		t.Fatal(err)
	}
	here.move(t, "it01/S001.md", "backlog/S001.md")
	here.move(t, "it01/K003", "backlog/K003")
	here.mustSync(t)
	mustWrite(t, there.Store, "change", story, dated("better", "pending", "2026-01-02", "a"))
	mustWrite(t, there.Store, "change", "sample/it01/K003/README.md", strings.Replace(spikeText, "title: a", "title: b", 1))

	there.mustSync(t)
	here.mustSync(t)

	checkSame(t, here, there)
	checkContent(t, here.root, unplanned, dated("better", "pending", "2026-01-02", "a"))
	checkContent(t, there.root, "sample/backlog/K003/README.md", strings.Replace(spikeText, "title: a", "title: b", 1))
	checkContent(t, there.root, "sample/backlog/K003/code/main.go", "package main\n\nfunc main() {}\n")

	there.move(t, "backlog/K003", "it02/K003")
	there.mustSync(t)
	mustWrite(t, here.Store, "change", "sample/backlog/K003/README.md", spikeText)
	here.mustSync(t)
	there.mustSync(t)

	checkSame(t, here, there)
	checkContent(t, there.root, "sample/it02/K003/README.md", spikeText)
	if here.has("sample/backlog/K003") || there.has("sample/backlog/K003") {
		t.Error("the spike is also in the backlog")
	}
}

func TestOfTwoItemsWithOneNumberTheOneOfTheBacklogOrTheOtherTakesTheNext(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "create", "sample/backlog/B003.md", titled("from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create", "sample/it01/S003.md", titled("from here"))
	here.mustExchange(t)
	there.mustExchange(t)
	checkContent(t, there.root, "sample/it01/S004.md", titled("from here"))

	mustWrite(t, there.Store, "create", "sample/it01/S005.md", titled("five from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create", "sample/backlog/S005.md", titled("five from here"))
	here.mustExchange(t)
	there.mustExchange(t)

	checkSame(t, here, there)
	checkContent(t, there.root, "sample/backlog/B003.md", titled("from there"))
	checkContent(t, there.root, "sample/it01/S005.md", titled("five from there"))
	checkContent(t, there.root, "sample/backlog/S006.md", titled("five from here"))
}

func TestAnItemThatOneHostPlansAndTheOtherTakesToTheBacklogIsLeftInOneByThePerson(t *testing.T) {
	here, there := withTwoIterations(t)
	here.move(t, "it01/K003", "it02/K003")
	if err := os.Mkdir(there.Path("sample/backlog"), 0o700); err != nil {
		t.Fatal(err)
	}
	there.move(t, "it01/K003", "backlog/K003")
	byHand(t, there.root, "sample/backlog/K003/code/main.go", "package main\n")
	there.mustSync(t)

	checkSays(t, here.Exchange(), 1, "spike 3 of sample (each moved it to another place, so take it out of one of the two)")
}
