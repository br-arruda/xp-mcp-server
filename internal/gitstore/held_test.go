package gitstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// stopAtTheCommit starts another process that writes the stories, and answers once it changed the files and waits for
// its git to commit them, until it is let go on.
func stopAtTheCommit(t *testing.T, root string) (writer *exec.Cmd, goOn func()) {
	t.Helper()
	stopped, let := make(chan struct{}), make(chan struct{})
	gittest.BeforeGit(t, "commit --quiet", func(call *standin.Call) standin.Then {
		close(stopped)
		for call.Sleep(10 * time.Millisecond) {
			select {
			case <-let:
				return standin.GoOn
			default:
			}
		}
		return standin.Exit(1)
	})
	writer, output := writerProcess(root, "half", 1)
	if err := writer.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- writer.Wait() }()
	select {
	case <-stopped:
	case err := <-ended:
		t.Fatalf("the other process ended before its commit: %v\n%s", err, output)
	}
	t.Cleanup(func() { _ = writer.Process.Kill() })
	return writer, func() {
		close(let)
		if err := <-ended; err != nil {
			t.Errorf("the other process: %v\n%s", err, output)
		}
	}
}

func readStory(store gitstore.Store) (content string, err error) {
	err = store.Read(func(tree fs.FS) error {
		text, err := fs.ReadFile(tree, story)
		content = string(text)
		return err
	})
	return content, err
}

func twoStories(t *testing.T) (gitstore.Store, string) {
	t.Helper()
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/stories/S002.md", before)
	return store, root
}

func TestWhatOnlyReadsIsAnsweredWithTheLastCommitWhileAnotherProcessIsInTheMiddleOfAWrite(t *testing.T) {
	gitstore.WaitForALockOnly(t, time.Second)
	store, root := twoStories(t)
	gitstore.ReadAfter(t, 50*time.Millisecond)
	_, goOn := stopAtTheCommit(t, root)
	if half, err := os.ReadFile(store.Path(story)); err != nil || string(half) == before {
		t.Fatalf("the story in the folder is %q (%v), want it already changed", half, err)
	}
	var met gitstore.Met

	content, err := readStory(store.Briefly(&met))

	if err != nil || content != before {
		t.Errorf("the story read is %q (%v), want it as it was last committed", content, err)
	}
	notices := strings.Join(met.Notices(), "\n")
	for _, part := range []string{"a write is in course", "last committed"} {
		if !strings.Contains(notices, part) {
			t.Errorf("the notices are %q, want %q", notices, part)
		}
	}
	goOn()
	if content, err := readStory(store.Briefly(&met)); err != nil || !strings.HasPrefix(content, before+"- half") || len(met.Notices()) > 0 {
		t.Errorf("after the write the story read is %q (%v), with the notices %q; want what was written, and none", content, err, met.Notices())
	}
}

func TestWhatOnlyReadsIsAnsweredWhateverIsInTheFolderWhileAnotherHoldsTheLock(t *testing.T) {
	gitstore.ReadAfter(t, 50*time.Millisecond)
	for name, test := range map[string]struct {
		prepare func(t *testing.T) host
		want    string
	}{
		"nothing is committed yet": {func(t *testing.T) host {
			h := newHost(t, "")
			gittest.IsolateFromTheUser(t)
			gittest.Git(t, "", "init", "--quiet", h.root)
			byHand(t, h.root, story, before)
			return h
		}, ""},
		"no repository is there yet": {func(t *testing.T) host {
			h := newHost(t, "")
			gittest.IsolateFromTheUser(t)
			if err := os.MkdirAll(filepath.Join(h.root, ".git"), 0o700); err != nil {
				t.Fatal(err)
			}
			return h
		}, ""},
		"a merge is open": {func(t *testing.T) host {
			here, there, _ := twoHosts(t)
			mustWrite(t, there.Store, "change", story, titled("there"))
			there.mustExchange(t)
			mustWrite(t, here.Store, "change", story, titled("here"))
			if out := here.Sync(); len(out.Conflicts) != 1 {
				t.Fatalf("Sync() = %+v, want a merge to solve", out)
			}
			return here
		}, titled("here")},
		"a join was left unfinished": {func(t *testing.T) host {
			store, root := sample(t)
			gittest.WriteFile(t, filepath.Join(root, ".git", "xp-joining"), "{}")
			return host{store, root}
		}, before},
	} {
		t.Run(name, func(t *testing.T) {
			h := test.prepare(t)
			defer hold(t, h, "xp-lock")()
			var met gitstore.Met

			content, err := readStory(h.Briefly(&met))

			if missing := errors.Is(err, fs.ErrNotExist); content != test.want || missing != (test.want == "") || err != nil && !missing {
				t.Errorf("the story read is %q (%v), want %q", content, err, test.want)
			}
			if len(met.Notices()) != 1 {
				t.Errorf("the notices are %q, want one", met.Notices())
			}
		})
	}
}

// readFiles answers each file as it is read, why it cannot be, and nothing for one that is not there.
func readFiles(t *testing.T, store gitstore.Store, files ...string) map[string]string {
	t.Helper()
	read := map[string]string{}
	if err := store.Read(func(tree fs.FS) error {
		for _, file := range files {
			content, err := fs.ReadFile(tree, file)
			if err == nil {
				read[file] = string(content)
			} else if !errors.Is(err, fs.ErrNotExist) {
				read[file] = err.Error()
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return read
}

func TestWhatOnlyReadsHasEachFileAsItWasCommittedWhateverTheAttributesOfASpikeSayWhileAnotherHoldsTheLock(t *testing.T) {
	store, root := sample(t)
	want := map[string]string{
		"sample/spikes/K002/README.md":      spikeText,
		"sample/spikes/K002/.gitattributes": "README.md export-ignore\nversion.txt export-subst\nrun.cmd eol=crlf\n",
		"sample/spikes/K002/version.txt":    "$Format:%H$\n",
		"sample/spikes/K002/run.cmd":        "echo\n",
		"sample/spikes/K002/empty.txt":      "",
	}
	for file, content := range want {
		byHand(t, root, file, content)
	}
	mustWrite(t, store, "commits them", story, titled("b"))
	defer hold(t, host{store, root}, "xp-lock")()
	gitstore.ReadAfter(t, 50*time.Millisecond)

	read := readFiles(t, store.Briefly(&gitstore.Met{}), slices.Collect(maps.Keys(want))...)

	if !maps.Equal(read, want) {
		t.Errorf("the files read are %q, want %q", read, want)
	}
}

func TestOneCommandAsksGitForTheLastCommitOnceWhileAnotherHoldsTheLock(t *testing.T) {
	store, root := sample(t)
	defer hold(t, host{store, root}, "xp-lock")()
	gitstore.ReadAfter(t, 50*time.Millisecond)
	var asked atomic.Int32
	gittest.BeforeGit(t, "ls-tree", func(*standin.Call) standin.Then {
		asked.Add(1)
		return standin.GoOn
	})
	var met gitstore.Met

	for range 2 {
		if content, err := readStory(store.Briefly(&met)); err != nil || content != before {
			t.Errorf("the story read is %q (%v), want it as it was last committed", content, err)
		}
	}

	if asked.Load() != 1 {
		t.Errorf("git was asked for the files of the commit %d times, want once", asked.Load())
	}
}

func checkRefusal(t *testing.T, err error, says ...string) {
	t.Helper()
	for _, part := range append(says, "what was asked was not done", "goes away by itself", "no file has to be removed") {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("Write() error = %v, want %q in it", err, part)
		}
	}
}

func TestAWriteThatIsRefusedSaysWhichProcessHoldsTheLockSinceWhenAndWhatItDoes(t *testing.T) {
	store, root := twoStories(t)
	gitstore.WaitForALockOnly(t, 50*time.Millisecond)
	started := time.Now()
	writer, goOn := stopAtTheCommit(t, root)
	since := []string{started.Format("2006-01-02 15:04"), time.Now().Format("2006-01-02 15:04")}

	err := write(store, "another", story, titled("b"))

	checkRefusal(t, err, fmt.Sprintf("process %d (xp edit in acme/repo/sample) has held the lock of the project acme/repo/sample in %s since ", writer.Process.Pid, root))
	if err != nil && !strings.Contains(err.Error(), since[0]) && !strings.Contains(err.Error(), since[1]) {
		t.Errorf("Write() error = %v, want it to say since when, %s", err, since[0])
	}
	goOn()

	// One of an earlier release leaves nothing about itself.
	defer hold(t, host{store, root}, "xp-lock")()
	err = write(store, "another", story, titled("b"))
	checkRefusal(t, err, "another xp, or something that it started, holds the lock")
	if err != nil && strings.Contains(err.Error(), "process ") {
		t.Errorf("Write() error = %v, and the process that it names had ended its write", err)
	}
}

func TestAWriteThatIsRefusedDoesNotSayThatAProcessThatEndedStartedWhatHoldsTheLock(t *testing.T) {
	store, root := sample(t)
	gitstore.WaitForALockOnly(t, 50*time.Millisecond)
	ended := exec.Command(os.Args[0], "-test.run=^$")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	defer hold(t, host{store, root}, "xp-lock")()
	signature := fmt.Sprintf(`{"Process":%d,"Since":"2026-12-01T10:00:00Z","Command":"xp edit","Project":"acme/repo/sample"}`, ended.Process.Pid)
	if err := os.WriteFile(filepath.Join(root, ".git", "xp-lock"), []byte(signature), 0o600); err != nil {
		t.Fatal(err)
	}

	err := write(store, "another", story, titled("b"))

	checkRefusal(t, err, fmt.Sprintf("process %d (xp edit in acme/repo/sample), which took the lock", ended.Process.Pid),
		"ended, and what holds it now is something that it started, such as a git or a hook, or an xp of an earlier release")
}

func TestTheExchangeOfWhatOnlyReadsIsPassedOverWhileAnotherHoldsTheLockAndTheReadingWaitsNoMore(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "change", story, titled("there"))
	there.mustExchange(t)
	letGo := hold(t, here, "xp-lock")
	gitstore.ReadAfter(t, 50*time.Millisecond)
	var met gitstore.Met
	started := time.Now()

	out := here.Briefly(&met).Exchange()

	if out.Reason != "" || out.UpToDate || out.Arrived > 0 {
		t.Errorf("Exchange() = %+v, want nothing done and nothing to say", out)
	}
	gitstore.ReadAfter(t, time.Hour)
	if content, err := readStory(here.Briefly(&met)); err != nil || content != before {
		t.Errorf("the story read is %q (%v), want it as it was last committed here", content, err)
	}
	if took := time.Since(started); took > time.Minute {
		t.Errorf("the exchange and the reading took %v, want one short wait for both", took)
	}
	letGo()
	mustWrite(t, here.Store, "change", "sample/stories/S002.md", titled("here"))
	defer hold(t, here, "xp-lock")()
	gitstore.ReadAfter(t, 50*time.Millisecond)
	checkSays(t, here.Briefly(&gitstore.Met{}).Exchange(), 1, "another command of xp is writing in the records now")
}
