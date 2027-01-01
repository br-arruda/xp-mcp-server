//go:build unix

package gitstore_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func notAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
}

// readOnly has the system refuse to change what is in the folder, until the end of the test or the function it answers.
func readOnly(t *testing.T, folder string) (writable func()) {
	t.Helper()
	notAsRoot(t)
	chmod(t, folder, 0o500)
	writable = func() { _ = os.Chmod(folder, 0o700) }
	t.Cleanup(writable)
	return writable
}

func checkRefusedBySystem(t *testing.T, err error, file string) {
	t.Helper()
	if err == nil {
		t.Fatal("the write was not refused")
	}
	for _, want := range []string{file, `the system says "permission denied"`, "so nothing was written; try again once it can be changed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q in it", err, want)
		}
	}
}

func TestARecordThatTheSystemRefusesToReplaceLeavesEveryFileAsItWasUntilItCanBeChanged(t *testing.T) {
	store, root := sample(t)
	writable := readOnly(t, store.Path("sample/stories"))

	err := writeBoth(store)

	checkRefusedBySystem(t, err, store.Path(story)+" could not be changed")
	checkContent(t, root, "sample/project.md", "---\n---\n")
	checkContent(t, root, story, before)
	checkCommits(t, root, "create story A sample/stories/S001.md")
	checkStatus(t, root, "")
	noFileWrittenFor(t, root)

	writable()
	if err := writeBoth(store); err != nil {
		t.Errorf("Write() once the file can be changed error = %v", err)
	}
}

func TestWhatTheSystemRefusesBeforeARecordIsReplacedIsNamedToo(t *testing.T) {
	for name, test := range map[string]struct {
		readOnly func(gitstore.Store, string) string
		file     string
		named    func(gitstore.Store, string) string
	}{
		"the folder of a new record": {
			func(store gitstore.Store, _ string) string { return store.Path("sample/iterations") }, "sample/iterations/02.md",
			func(store gitstore.Store, _ string) string {
				return store.Path("sample/iterations/02.md") + " could not be changed"
			},
		},
		"the folders above it": {
			func(store gitstore.Store, _ string) string { return store.Path("sample") }, "sample/spikes/K003/spike.md",
			func(store gitstore.Store, _ string) string {
				return store.Path("sample/spikes") + " could not be changed"
			},
		},
		"what is written before it takes the place of a record": {
			func(_ gitstore.Store, root string) string { return filepath.Join(root, ".git") }, story,
			func(_ gitstore.Store, root string) string {
				return filepath.Join(root, ".git", "xp-new") + " could not be changed"
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			readOnly(t, test.readOnly(store, root))

			err := write(store, "change", test.file, titled("changed"))

			checkRefusedBySystem(t, err, test.named(store, root))
			checkContent(t, root, story, before)
			checkStatus(t, root, "")
		})
	}
}

func TestALockThatTheSystemDoesNotLetXPTakeIsNamed(t *testing.T) {
	store, root := sample(t)
	lock := filepath.Join(root, ".git", "xp-lock")
	chmod(t, lock, 0o400)
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	err := write(store, "change", story, before+"more\n")

	checkRefusedBySystem(t, err, lock+" could not be changed")
	checkContent(t, root, story, before)
}

func TestWhatArrivesAndTheSystemRefusesDoesNotDenyTheWriteThatWasRecordedAndArrivesOnceItCan(t *testing.T) {
	here, there, _ := twoHosts(t)
	const other = "sample/bugs/B003.md"
	mustWrite(t, here.Store, "create bug", other, titled("c"))
	here.mustExchange(t)
	there.mustExchange(t)
	mustWrite(t, there.Store, "change", other, titled("from there"))
	there.mustExchange(t)
	writable := readOnly(t, here.Path("sample/bugs"))
	mustWrite(t, here.Store, "change", story, titled("from here"))

	out := here.Exchange()

	want := here.Path(other) + ` could not be changed, and the system says "permission denied", so what was not exchanged with the remote ` +
		"yet waits; the next exchange goes on once it can be changed"
	if out.Reason != want || out.Waiting != 1 {
		t.Errorf("Exchange() = %+v, want one commit waiting and %q", out, want)
	}
	checkContent(t, here.root, story, titled("from here"))
	writable()
	here.mustExchange(t)
	checkContent(t, here.root, other, titled("from there"))
}

func TestALockOfGitThatTheSystemDoesNotLetXPTakeAwayIsNamed(t *testing.T) {
	store, root := sample(t)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)
	readOnly(t, filepath.Dir(lock))

	err := write(store, "change", story, before+"more\n")

	checkRefusedBySystem(t, err, lock+" could not be changed")
}

func TestWhatTheSystemRefusesInTheFolderOfTheCommitIsNamed(t *testing.T) {
	for name, when := range map[string]int32{
		// A person took the right to write away while the hooks ran.
		"when the texts are laid": 2,
		// A killed command left there what cannot be removed.
		"when what is left there is taken away": 0,
	} {
		t.Run(name, func(t *testing.T) {
			// A test is skipped only from its own goroutine, and not from the one of the stand-in.
			notAsRoot(t)
			store, root, _ := withHooks(t)
			byHand(t, root, story, before+"by hand\n")
			folder := filepath.Join(root, ".git", "xp-commit")
			writable := func() {}
			if when == 0 {
				gittest.WriteFile(t, filepath.Join(folder, "projects", "a.md"), "a")
				writable = readOnly(t, filepath.Join(folder, "projects"))
			}
			var asked atomic.Int32
			// It is asked what the commit has right before the texts are laid, in the turn before the hooks and in the one after.
			gittest.BeforeGit(t, "ls-tree -r", func(*standin.Call) standin.Then {
				if asked.Add(1) == when {
					writable = readOnly(t, filepath.Dir(folder))
				}
				return standin.GoOn
			})

			err := write(store, "other", secondStory, before)

			checkRefusedBySystem(t, err, folder+" could not be changed")
			checkContent(t, root, story, before+"by hand\n")
			writable()
			mustWrite(t, store, "other", secondStory, before)
			checkCommits(t, root, "other A "+secondStory, "sample it01: S001 changed by hand M "+story)
			checkStatus(t, root, "")
		})
	}
}
