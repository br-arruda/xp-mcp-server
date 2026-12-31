//go:build unix

// What these tests prove Windows cannot have: a name that it refuses, a mode of a file, or a git that outlives the
// command that started it.

package gitstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestAFileWithANameThatWindowsCannotHaveIsStillWrittenWhereItIs(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	byHand(t, root, "sample/spikes/K002/old/a:b.go", "by hand")
	mustWrite(t, store, "commits it", story, before+"1\n")

	mustWrite(t, store, "changes it", "sample/spikes/K002/old/a:b.go", "changed")

	checkCommits(t, root, "changes it M sample/spikes/K002/old/a:b.go")
}

func TestANameThatWindowsCannotHaveWrittenByHandIsRefusedByTheHooks(t *testing.T) {
	store, root, _ := withHooks(t)
	const code = "sample/spikes/K002/run:me.sh"
	mustWrite(t, store, "create spike", "sample/spikes/K002/README.md", spikeText)
	byHand(t, root, code, "echo\n")

	err := write(store, "other", "sample/stories/S002.md", before)

	checkHooksRefuse(t, root, err, filepath.Join(root, ofRepository, code)+": Windows cannot have this name (check-illegal-windows-names); rename it",
		"changed by hand")
}

func TestTheFileOfARecordKeepsItsModeAndANewOneIsOfThePersonAlone(t *testing.T) {
	store, _ := sample(t)
	if err := os.Chmod(store.Path("sample/project.md"), 0o640); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, store, "change", "sample/project.md", "---\nlanguage:\n---\n")

	for path, want := range map[string]fs.FileMode{"sample/project.md": 0o640, story: 0o600, "sample/stories": 0o700 | fs.ModeDir} {
		if info, err := os.Stat(store.Path(path)); err != nil || info.Mode() != want {
			t.Errorf("mode of %s = %v (%v), want %v", path, info, err, want)
		}
	}
}

func TestTheNextWriteWaitsForTheGitThatAKilledCommandLeftRunning(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/stories/S002.md", before)
	started := filepath.Join(t.TempDir(), "started")
	// What git reads from xp has to be all there before xp is killed.
	beforeTheCommitOfXP(t, func(call *standin.Call) standin.Then {
		call.ReadInput()
		then := standin.Touch(started)(call)
		call.Sleep(500 * time.Millisecond)
		return then
	})
	process, _ := writerProcess(root, "killed", 1)
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	waitForFile(t, started)
	if err := process.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = process.Wait()

	mustWrite(t, store, "the next one", "sample/project.md", "---\nlanguage:\n---\n")

	checkCommits(t, root, "the next one M sample/project.md", "- killed 0 M "+story+" M sample/stories/S002.md")
	checkStatus(t, root, "")
}

// Windows lets only some people make a link.
func TestTheFirstProjectThatIsRefusedLeavesTheRecordsThatAreReachedByALink(t *testing.T) {
	store, root := newStore(t)
	elsewhere := root + "-elsewhere"
	if err := errors.Join(os.Mkdir(elsewhere, 0o700), os.Symlink(elsewhere, root)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.Hold(filepath.Join(root, ".git", "xp-new"), math.MaxInt))

	err := write(store, "create project", "sample/project.md", "---\n---\n")

	if err == nil || !strings.Contains(err.Error(), "is in use by another program") {
		t.Errorf("Write() error = %v, want it refused", err)
	}
	if target, err := os.Readlink(root); err != nil || target != elsewhere {
		t.Errorf("the link to the records leads to %q (%v), want %q", target, err, elsewhere)
	}
	if _, err := os.Lstat(filepath.Join(root, "acme")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the repository: %v, want none", err)
	}
}

// Below a link that leads nowhere every system says that nothing is there, as Windows also says below a file.
func TestALinkThatAPersonPutsWhereARefusedWriteWantsAFolderStays(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create spike", newSpike, titled("spike"))
	link := store.Path("sample/spikes/K002/data")
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.HoldWhile(store.Path(story), 1, func() {
		if err := os.Symlink("nowhere", link); err != nil {
			t.Error(err)
		}
	}))

	err := writeInOrder(store, story, newCode)

	if err == nil {
		t.Error("Write() error = nil, want it refused")
	}
	if target, err := os.Readlink(link); err != nil || target != "nowhere" {
		t.Errorf("the link of the person leads to %q (%v), want it as it was", target, err)
	}
	checkContent(t, root, story, before)
}

// keepFromRemoval has the system refuse to remove file, as Windows does while another program has it open, until the
// function it answers is called.
func keepFromRemoval(t *testing.T, file string) (letRemove func()) {
	t.Helper()
	chmod(t, filepath.Dir(file), 0o500)
	letRemove = func() { _ = os.Chmod(filepath.Dir(file), 0o700) }
	t.Cleanup(letRemove)
	return letRemove
}

func TestAWriteThatWaitsForTheGitOfAKilledXPIsToldThatTheProcessEnded(t *testing.T) {
	store, root := twoStories(t)
	gitstore.WaitForALockOnly(t, 50*time.Millisecond)
	writer, _ := stopAtTheCommit(t, root)
	if err := writer.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the process that was killed is no more", func() bool { return syscall.Kill(writer.Process.Pid, 0) != nil })

	err := write(store, "another", story, titled("b"))

	checkRefusal(t, err, fmt.Sprintf("process %d (xp edit in acme/repo/sample), which took the lock", writer.Process.Pid), "ended, and what holds it now is something that it started")
}

func TestWhatOnlyReadsFollowsALinkWhileAnotherHoldsTheLockAsItDoesWithTheLockFree(t *testing.T) {
	store, root := sample(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	links := map[string]string{
		"sample/stories/S002.md": "notes/two.md",
		"sample/stories/S003.md": "S002.md",
		"sample/stories/S004.md": "../../../../acme/repo/sample/stories/S001.md",
		"sample/stories/S005.md": outside,
		"sample/stories/S006.md": "nowhere.md",
		"other":                  "sample",
		"another":                "other/",
	}
	byHand(t, root, "sample/stories/notes/two.md", titled("two"))
	if err := os.WriteFile(outside, []byte(titled("outside")), 0o600); err != nil {
		t.Fatal(err)
	}
	for link, target := range links {
		if err := os.Symlink(target, store.Path(link)); err != nil {
			t.Fatal(err)
		}
	}
	here := host{store, root}
	here.git(t, "add", ".")
	here.git(t, "commit", "--quiet", "--message", "the links")
	delete(links, "other")
	delete(links, "another")
	files := append(slices.Collect(maps.Keys(links)), "other/stories/S001.md", "other/stories/S002.md", "another/stories/S001.md")
	want := readFiles(t, store, files...)
	if len(want) != 7 {
		t.Fatalf("with the lock free the files read are %q, want all but the one that leads nowhere", want)
	}
	byHand(t, root, story, titled("not committed"))
	defer hold(t, here, "xp-lock")()
	gitstore.ReadAfter(t, 50*time.Millisecond)

	read := readFiles(t, store.Briefly(&gitstore.Met{}), files...)

	if !maps.Equal(read, want) {
		t.Errorf("the files read are %q, want them as with the lock free, %q", read, want)
	}
}

func TestALinkThatLeadsToItselfIsNoFileToWhatOnlyReadsWhileAnotherHoldsTheLock(t *testing.T) {
	store, root := sample(t)
	for _, link := range []string{"sample/stories/S002.md", "other"} {
		if err := os.Symlink(filepath.Base(link), store.Path(link)); err != nil {
			t.Fatal(err)
		}
	}
	here := host{store, root}
	here.git(t, "add", ".")
	here.git(t, "commit", "--quiet", "--message", "the links")
	defer hold(t, here, "xp-lock")()
	gitstore.ReadAfter(t, 50*time.Millisecond)

	err := store.Briefly(&gitstore.Met{}).Read(func(tree fs.FS) error {
		for _, file := range []string{"sample/stories/S002.md", "other/project.md"} {
			if _, err := fs.Stat(tree, file); !errors.Is(err, syscall.ELOOP) {
				t.Errorf("Stat(%s) error = %v, want %v, as with the lock free", file, err, syscall.ELOOP)
			}
		}
		return nil
	})

	if err != nil {
		t.Error(err)
	}
}

func TestALinkThatLeadsOutOfTheRecordsIsReadFromEachFolderAlsoWhenTwoHaveTheSameCommit(t *testing.T) {
	here, there, _ := twoHosts(t)
	if err := os.Symlink("../../../../../outside.md", here.Path("sample/stories/S003.md")); err != nil {
		t.Fatal(err)
	}
	here.git(t, "add", ".")
	here.git(t, "commit", "--quiet", "--message", "the link")
	here.mustSync(t)
	there.mustSync(t)
	if one, other := here.git(t, "rev-parse", "HEAD"), there.git(t, "rev-parse", "HEAD"); one != other {
		t.Fatalf("the commits are %s and %s, want the same", one, other)
	}
	gitstore.ReadAfter(t, 50*time.Millisecond)
	var met gitstore.Met
	for side, h := range map[string]host{"here": here, "there": there} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(h.root), "outside.md"), []byte(side), 0o600); err != nil {
			t.Fatal(err)
		}
		defer hold(t, h, "xp-lock")()

		read := readFiles(t, h.Briefly(&met), "sample/stories/S003.md")

		if read["sample/stories/S003.md"] != side {
			t.Errorf("%s the link is read as %q, want %q", side, read, side)
		}
	}
}
