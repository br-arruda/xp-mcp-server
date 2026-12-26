//go:build unix

package gitstore_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
)

// readOnly has the system refuse to change what is in the folder, until the end of the test or the function it answers.
func readOnly(t *testing.T, folder string) (writable func()) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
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
	writable := readOnly(t, store.Path("sample/it01"))

	err := writeBoth(store)

	checkRefusedBySystem(t, err, store.Path(story)+" could not be changed")
	checkContent(t, root, "sample/project.md", "---\n---\n")
	checkContent(t, root, story, before)
	checkCommits(t, root, "create story A sample/it01/S001.md")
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
		"the new folder of a record": {
			func(store gitstore.Store, _ string) string { return store.Path("sample") }, "sample/it02/iteration.md",
			func(store gitstore.Store, _ string) string {
				return "could not be moved to " + store.Path("sample/it02")
			},
		},
		"the folders above it": {
			func(store gitstore.Store, _ string) string { return store.Path("sample") }, "sample/it02/K003/spike.md",
			func(store gitstore.Store, _ string) string {
				return store.Path("sample/it02") + " could not be changed"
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
	const other = "sample/it02/S003.md"
	mustWrite(t, here.Store, "create story", other, titled("c"))
	here.mustExchange(t)
	there.mustExchange(t)
	mustWrite(t, there.Store, "change", other, titled("from there"))
	there.mustExchange(t)
	writable := readOnly(t, here.Path("sample/it02"))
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
