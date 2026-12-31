package gitstore_test

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func writeBoth(store gitstore.Store) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, "sample/project.md")
		_, _ = fs.ReadFile(tree, story)
		return gitstore.Change{Message: "edit both", Files: []records.File{
			{Path: "sample/project.md", Content: []byte("---\n---\n# changed\n")},
			{Path: story, Content: []byte(before + "\nchanged\n")},
		}}, nil
	}, noAnswer)
}

func noFileWrittenFor(t *testing.T, root string) {
	t.Helper()
	if left, err := filepath.Glob(filepath.Join(root, ".git", "xp-new*")); err != nil || len(left) > 0 {
		t.Errorf("written for the records and left there: %v (%v), want none", left, err)
	}
}

func TestARecordThatAnotherProgramKeepsOpenOnWindowsLeavesEveryFileAsItWasUntilItIsClosed(t *testing.T) {
	// The first is written before any other, so no undo writes over what it left.
	for _, held := range []string{"sample/project.md", story} {
		t.Run(held, func(t *testing.T) {
			store, root := sample(t)
			t.Cleanup(system.Pretend(true))
			release := inuse.Hold(store.Path(held), math.MaxInt)

			err := writeBoth(store)

			if err == nil || !strings.Contains(err.Error(), store.Path(held)+" is in use by another program, so nothing was written; try again") {
				t.Errorf("Write() error = %v, want one that names the record that is in use", err)
			}
			checkContent(t, root, "sample/project.md", "---\n---\n")
			checkContent(t, root, story, before)
			checkCommits(t, root, "create story A sample/stories/S001.md")
			checkStatus(t, root, "")
			noFileWrittenFor(t, root)

			release()
			if err := writeBoth(store); err != nil {
				t.Fatalf("Write() once the record is closed error = %v", err)
			}
			checkContent(t, root, story, before+"\nchanged\n")
			checkCommits(t, root, "edit both M sample/project.md M sample/stories/S001.md")
		})
	}
}

func TestARecordThatAnotherProgramKeepsOpenOnWindowsHoldsBackTheJoinUntilItIsClosed(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "change", story, titled("from there"))
	there.mustExchange(t)
	t.Cleanup(system.Pretend(true))
	release := inuse.Hold(here.Path(story), math.MaxInt)

	out := here.Sync()

	want := here.Path(story) + " is in use by another program, so what was not exchanged with the remote yet waits; the next exchange goes on once it is closed"
	if out.Reason != want {
		t.Errorf("Sync() = %+v, want %q", out, want)
	}
	checkContent(t, here.root, story, before)
	checkStatus(t, here.root, "")
	noFileWrittenFor(t, here.root)

	release()
	here.mustSync(t)
	checkContent(t, here.root, story, titled("from there"))
}

func TestAJoinThatAKilledCommandLeftAndAnOpenRecordStopsAgainIsSaidAndFinishedByTheNextCommand(t *testing.T) {
	here, there, remote := twoHosts(t)
	mustWrite(t, there.Store, "change", story, titled("from there"))
	mustWrite(t, there.Store, "create", "sample/stories/S003.md", titled("three from there"))
	there.mustExchange(t)
	t.Run("killed", func(t *testing.T) {
		gittest.BeforeGit(t, "read-tree -i -m", standin.KillTheCaller)
		if err := syncProcess(here, remote).Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})
	if !here.has("sample/stories/S003.md") {
		t.Fatal("the command was killed before the folder changed")
	}
	// What the killed command wrote of the join is back as it was, so the next one has it to do.
	byHand(t, here.root, story, before)
	t.Cleanup(system.Pretend(true))
	release := inuse.Hold(here.Path(story), math.MaxInt)

	err := here.Read(func(fs.FS) error { return nil })

	want := here.Path(story) + " is in use by another program, so the join of what another host wrote, which a command " +
		"left unfinished, stopped midway again; once it is closed, the next command of xp finishes it"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("Read() error = %v, want %q", err, want)
	}
	noFileWrittenFor(t, here.root)

	release()
	if err := here.Read(func(fs.FS) error { return nil }); err != nil {
		t.Fatal(err)
	}
	checkContent(t, here.root, story, titled("from there"))
	checkContent(t, here.root, "sample/stories/S003.md", titled("three from there"))
	checkStatus(t, here.root, "")
}

func TestARecordThatAnotherProgramOpensForAMomentOnWindowsIsRemoved(t *testing.T) {
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.Hold(store.Path(story), 3))

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, story)
		return gitstore.Change{Message: "remove", Removed: []string{story}}, nil
	}, noAnswer)

	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkCommits(t, root, "remove D "+story)
}

// saves is what a person does to a file while xp waits for it.
func saves(t *testing.T, file, content string) func() {
	return func() {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Error(err)
		}
	}
}

func TestWhatAPersonSavesWhileARecordIsWaitedForIsCommittedApartAndTheWriteIsMadeAgainFromIt(t *testing.T) {
	const saved = before + "by hand\n"
	for name, test := range map[string]struct {
		change func(content []byte) gitstore.Change
		commit string
		at     string
	}{
		"replaced": {func(content []byte) gitstore.Change {
			return gitstore.Change{Files: []records.File{{Path: story, Content: append(content, "by xp\n"...)}}}
		}, "again M " + story, story},
		"removed": {func([]byte) gitstore.Change {
			return gitstore.Change{Removed: []string{story}}
		}, "again D " + story, ""},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			t.Cleanup(system.Pretend(true))
			t.Cleanup(inuse.HoldWhile(store.Path(story), 1, saves(t, store.Path(story), saved)))

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				content, err := fs.ReadFile(tree, story)
				change := test.change(content)
				change.Message = "again"
				return change, err
			}, noAnswer)

			if err != nil {
				t.Fatalf("Write() error = %v", err)
			}
			checkCommits(t, root, test.commit, "sample it01: S001 changed by hand M "+story, "create story A "+story)
			if got := gittest.Git(t, root, "show", "HEAD^:"+ofRepository+story); got != saved {
				t.Errorf("the commit of the change by hand has %q, want %q", got, saved)
			}
			if test.at != "" {
				checkContent(t, root, test.at, saved+"by xp\n")
			}
			checkStatus(t, root, "")
			noFileWrittenFor(t, root)
		})
	}
}

func TestTheUndoOfAWriteThatWaitsForARecordLeavesWhatAPersonSavesMeanwhile(t *testing.T) {
	const created = "sample/iterations/02.md"
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	beforeTheCommitOfXP(t, func(*standin.Call) standin.Then {
		for _, file := range []string{story, created} {
			t.Cleanup(inuse.HoldWhile(store.Path(file), 1, saves(t, store.Path(file), "mine\n")))
		}
		return standin.Exit(1)
	})

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, err := fs.ReadFile(tree, story)
		return gitstore.Change{Message: "refused", Files: []records.File{
			{Path: story, Content: []byte("by xp")}, {Path: created, Content: []byte("by xp")},
		}}, err
	}, noAnswer)

	if err == nil {
		t.Error("Write() error = nil, want the failure of git")
	}
	for _, file := range []string{story, created} {
		checkContent(t, root, file, "mine\n")
	}
}

func TestWhatAPersonSavesWhileAJoinWaitsForARecordIsJoinedAndNotOverwritten(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, here.Store, "change", story, dated("a", "pending", "2026-01-01T00:00:00.000Z", "a"))
	here.mustExchange(t)
	there.mustExchange(t)
	mustWrite(t, there.Store, "change", story, dated("b", "pending", "2026-01-02T00:00:00.000Z", "a"))
	there.mustExchange(t)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.HoldWhile(here.Path(story), 1, saves(t, here.Path(story), dated("a", "pending", "2026-01-01T00:00:00.000Z", "a, by hand"))))

	here.mustSync(t)

	checkContent(t, here.root, story, dated("b", "pending", "2026-01-02T00:00:00.000Z", "a, by hand"))
	checkStatus(t, here.root, "")
	noFileWrittenFor(t, here.root)
}

func TestARecordThatAPersonPutsWhereAJoinWaitsToMoveAnotherIsNotOverwritten(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "create", "sample/stories/S003.md", titled("three from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create", "sample/stories/S003.md", titled("three from here"))
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.HoldWhile(here.Path("sample/stories/S003.md"), 1, saves(t, here.Path("sample/stories/S004.md"), titled("by hand"))))

	here.mustSync(t)

	checkContent(t, here.root, "sample/stories/S003.md", titled("three from there"))
	checkContent(t, here.root, "sample/stories/S004.md", titled("by hand"))
	checkContent(t, here.root, "sample/stories/S005.md", titled("three from here"))
}

func TestWhatAPersonSavesWhileAJoinThatAKilledCommandLeftWaitsIsNotOverwritten(t *testing.T) {
	const three, four = "sample/stories/S003.md", "sample/stories/S004.md"
	for name, test := range map[string]struct{ held, saved, three string }{
		"in the record that arrives":           {story, story, titled("three from there")},
		"where a record goes to be renumbered": {three, four, titled("three from here")},
	} {
		t.Run(name, func(t *testing.T) {
			here, there, remote := twoHosts(t)
			mustWrite(t, there.Store, "change", story, titled("from there"))
			mustWrite(t, there.Store, "create", three, titled("three from there"))
			there.mustExchange(t)
			mustWrite(t, here.Store, "create", three, titled("three from here"))
			t.Run("killed", func(t *testing.T) {
				gittest.BeforeGit(t, "read-tree -i -m", standin.KillTheCaller)
				if err := syncProcess(here, remote).Run(); err == nil {
					t.Fatal("the command was not killed")
				}
			})
			// As when it was killed before it got to what the next command waits for.
			if test.held == story {
				byHand(t, here.root, story, before)
			} else if err := os.Rename(here.Path(four), here.Path(three)); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(system.Pretend(true))
			t.Cleanup(inuse.HoldWhile(here.Path(test.held), 1, saves(t, here.Path(test.saved), titled("by hand"))))

			if err := here.Read(func(fs.FS) error { return nil }); err != nil {
				t.Fatalf("Read() error = %v", err)
			}

			checkContent(t, here.root, test.saved, titled("by hand"))
			checkContent(t, here.root, three, test.three)
		})
	}
}

func TestARecordThatIsSavedAgainAtEachTryWhileItIsWaitedForIsNamedAfterOneMoreWait(t *testing.T) {
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	saved, asked := before, 0
	t.Cleanup(inuse.HoldWhile(store.Path(story), math.MaxInt, func() {
		saved += "more\n"
		saves(t, store.Path(story), saved)()
	}))

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		asked++
		content, err := fs.ReadFile(tree, story)
		return gitstore.Change{Message: "change", Files: []records.File{{Path: story, Content: append(content, "by xp\n"...)}}}, err
	}, noAnswer)

	if err == nil || !strings.Contains(err.Error(), store.Path(story)+" is in use by another program, so nothing was written; try again once it is closed") {
		t.Errorf("Write() error = %v, want one that names the record that is in use", err)
	}
	if asked != 2 {
		t.Errorf("the write was made %d times, want one more after the first", asked)
	}
	checkContent(t, root, story, saved)
}

func TestOnWindowsANewRecordWithAFolderThatAnotherProgramHoldsForAMomentIsCreated(t *testing.T) {
	for name, created := range map[string]string{
		"spike": "sample/spikes/K002/spike.md", "project": "another/project.md",
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			t.Cleanup(system.Pretend(true))
			refused := 0
			t.Cleanup(inuse.HoldWhile(filepath.Join(root, ".git", "xp-new"), 3, func() { refused++ }))

			mustWrite(t, store, "create", created, titled("new"))

			if refused != 3 {
				t.Errorf("the new folder was refused %d times, want the 3 that another program holds it", refused)
			}
			checkContent(t, root, created, titled("new"))
			checkCommits(t, root, "create A "+created, "create story A "+story)
			checkStatus(t, root, "")
			noFileWrittenFor(t, root)
		})
	}
}

func TestOnWindowsANewRecordWithAFolderThatStaysHeldIsRefusedLeavesNothingAndIsCreatedOnceItIsFree(t *testing.T) {
	const created = newSpike
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	written := filepath.Join(root, ".git", "xp-new")
	release := inuse.Hold(written, math.MaxInt)

	err := write(store, "create", created, titled("new"))

	if want := written + " is in use by another program, so nothing was written; try again once it is closed"; err == nil || err.Error() != want {
		t.Errorf("Write() error = %v, want %q", err, want)
	}
	if _, err := os.Lstat(filepath.Dir(store.Path(created))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the spike: %v, want none", err)
	}
	checkCommits(t, root, "create story A "+story)
	checkStatus(t, root, "")
	noFileWrittenFor(t, root)

	release()
	mustWrite(t, store, "create", created, titled("new"))
	checkContent(t, root, created, titled("new"))
}

const newSpike = "sample/spikes/K002/spike.md"

func TestAWriteOfManyFilesWhoseNewFolderStaysHeldIsUndoneWholeAndIsMadeOnceItIsFree(t *testing.T) {
	const removed = "sample/stories/S003.md"
	store, root := sample(t)
	mustWrite(t, store, "create story", removed, titled("c"))
	t.Cleanup(system.Pretend(true))
	written := filepath.Join(root, ".git", "xp-new")
	var letRemove func()
	release := inuse.HoldWhile(written, math.MaxInt, func() {
		if letRemove == nil {
			letRemove = keepFromRemoval(t, filepath.Join(written, "spike.md"))
		}
	})
	t.Cleanup(release)
	writeAll := func() error {
		return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
			_, _ = fs.ReadFile(tree, story)
			_, _ = fs.ReadFile(tree, removed)
			return gitstore.Change{Message: "all", Removed: []string{removed}, Files: []records.File{
				{Path: story, Content: []byte(titled("changed"))}, {Path: newSpike, Content: []byte(titled("new"))},
			}}, nil
		}, noAnswer)
	}

	err := writeAll()

	if want := written + " is in use by another program, so nothing was written; try again once it is closed"; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Write() error = %v, want it to start with %q", err, want)
	}
	if letRemove == nil {
		t.Fatal("the new folder was not held")
	}
	checkContent(t, root, story, before)
	checkContent(t, root, removed, titled("c"))
	if _, err := os.Lstat(filepath.Dir(store.Path(newSpike))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the spike: %v, want none", err)
	}
	checkCommits(t, root, "create story A "+removed)
	checkStatus(t, root, "")

	release()
	letRemove()
	if err := writeAll(); err != nil {
		t.Fatalf("Write() once the folder is free error = %v", err)
	}
	checkCommits(t, root, "all A "+newSpike+" M "+story+" D "+removed, "create story A "+removed)
	checkStatus(t, root, "")
	noFileWrittenFor(t, root)
}

func TestANewSpikeWhoseCodeStaysHeldTwoFoldersDownLeavesNoFolder(t *testing.T) {
	const readme, code = "sample/spikes/K002/README.md", "sample/spikes/K002/a/b/x.py"
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	release := func() {}
	// The folder of the README is written at the same path, so the hold starts at the story, which comes after it.
	t.Cleanup(inuse.HoldWhile(store.Path(story), 1, func() {
		release = inuse.Hold(filepath.Join(root, ".git", "xp-new"), math.MaxInt)
		t.Cleanup(release)
	}))
	create := func() error {
		return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
			_, _ = fs.ReadFile(tree, story)
			return gitstore.Change{Message: "create", Files: []records.File{
				{Path: readme, Content: []byte(spikeText)}, {Path: story, Content: []byte(titled("changed"))}, {Path: code, Content: []byte("x\n")},
			}}, nil
		}, noAnswer)
	}

	err := create()

	if err == nil || !strings.Contains(err.Error(), "xp-new is in use by another program, so nothing was written") {
		t.Errorf("Write() error = %v, want one that names the new folder", err)
	}
	if _, err := os.Lstat(store.Path("sample/spikes/K002")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the spike: %v, want none", err)
	}
	checkContent(t, root, story, before)
	checkStatus(t, root, "")

	release()
	if err := create(); err != nil {
		t.Fatalf("Write() once the folder is free error = %v", err)
	}
	checkContent(t, root, code, "x\n")
}

func TestWhatAnAttemptLeftAndIsStillHeldStopsNoWriteAndNoJoinAndGoesAwayOnceItIsFree(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "change", story, titled("from there"))
	there.mustExchange(t)
	left := filepath.Join(here.root, ".git", "xp-new", "spike.md")
	gittest.WriteFile(t, left, "left")
	letRemove := keepFromRemoval(t, left)

	mustWrite(t, here.Store, "create", newSpike, titled("new"))
	mustWrite(t, here.Store, "change", newSpike, titled("changed"))
	here.mustSync(t)

	checkContent(t, here.root, newSpike, titled("changed"))
	checkContent(t, here.root, story, titled("from there"))
	checkStatus(t, here.root, "")
	if all, err := filepath.Glob(filepath.Join(here.root, ".git", "xp-new*")); err != nil || len(all) != 1 {
		t.Errorf("written for the records and left there: %v (%v), want only what is held", all, err)
	}

	letRemove()
	mustWrite(t, here.Store, "change", newSpike, titled("again"))
	noFileWrittenFor(t, here.root)
}

func TestAFolderThatAPersonCreatesWhileTheNewOneIsWaitedForIsKept(t *testing.T) {
	const created, note = "sample/spikes/K002/spike.md", "sample/spikes/K002/note.md"
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.HoldWhile(filepath.Join(root, ".git", "xp-new"), 1, func() { byHand(t, root, note, "mine\n") }))

	mustWrite(t, store, "create", created, titled("new"))

	checkContent(t, root, note, "mine\n")
	checkContent(t, root, created, titled("new"))
	noFileWrittenFor(t, root)
}

const newCode = "sample/spikes/K002/data/b/x.py"

func writeInOrder(store gitstore.Store, files ...string) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		change := gitstore.Change{Message: "change"}
		for _, file := range files {
			_, _ = fs.ReadFile(tree, file)
			change.Files = append(change.Files, records.File{Path: file, Content: []byte(titled("by xp"))})
		}
		return change, nil
	}, noAnswer)
}

func checkEmptyFolder(t *testing.T, folder string) {
	t.Helper()
	if inside, err := os.ReadDir(folder); err != nil || len(inside) > 0 {
		t.Errorf("%s has %v (%v), want it there and empty", folder, inside, err)
	}
}

func checkRefusedAsInUse(t *testing.T, err error, file string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), file+" is in use by another program, so nothing was written") {
		t.Errorf("Write() error = %v, want one that names %s", err, file)
	}
}

func TestAnEmptyFolderThatWasThereBeforeARefusedWriteStays(t *testing.T) {
	for name, test := range map[string]struct {
		held  string
		files []string
	}{
		"when the new folder in it stays held":                 {".git/xp-new", []string{newCode}},
		"when a later file stays held after one right in it":   {ofRepository + story, []string{"sample/spikes/K002/data/x.py", story}},
		"when a later file stays held after two folders in it": {ofRepository + story, []string{newCode, "sample/spikes/K002/data/c/d/y.py", story}},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			mustWrite(t, store, "create spike", newSpike, titled("spike"))
			folder := store.Path("sample/spikes/K002/data")
			if err := os.Mkdir(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(system.Pretend(true))
			held := filepath.Join(root, test.held)
			t.Cleanup(inuse.Hold(held, math.MaxInt))

			err := writeInOrder(store, test.files...)

			checkRefusedAsInUse(t, err, held)
			checkEmptyFolder(t, folder)
			checkContent(t, root, story, before)
			checkStatus(t, root, "")
		})
	}
}

func TestTheEmptyFolderOfARepositoryThatWasThereBeforeARefusedFirstProjectStays(t *testing.T) {
	store, root := newStore(t)
	if err := os.MkdirAll(store.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(system.Pretend(true))
	held := filepath.Join(root, ".git", "xp-new")
	t.Cleanup(inuse.Hold(held, math.MaxInt))

	err := write(store, "create project", "sample/project.md", "---\n---\n")

	checkRefusedAsInUse(t, err, held)
	checkEmptyFolder(t, store.Path())
}

func TestAFileThatAPersonSavesWhereARefusedWriteWantsAFolderStays(t *testing.T) {
	const data = "sample/spikes/K002/data"
	for name, test := range map[string]struct {
		held  string
		tries int
	}{
		// Only Windows says of a path below a file that nothing is there, as of one whose folder is still to be created.
		"before the folder is created": {ofRepository + story, 1},
		"in place of the folder":       {".git/xp-new", math.MaxInt},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			mustWrite(t, store, "create spike", newSpike, titled("spike"))
			t.Cleanup(system.Pretend(true))
			saved := false
			save := func() {
				if !saved {
					saved = true
					if err := os.RemoveAll(store.Path(data)); err != nil {
						t.Error(err)
					}
					saves(t, store.Path(data), "mine\n")()
				}
			}
			t.Cleanup(inuse.HoldWhile(filepath.Join(root, test.held), test.tries, save))

			err := writeInOrder(store, story, newCode)

			if err == nil || !saved {
				t.Errorf("Write() error = %v, and the person saved = %t, want it refused after that", err, saved)
			}
			checkContent(t, root, data, "mine\n")
			checkContent(t, root, story, before)
		})
	}
}

// refuseNewCode has a write create the folder data, and what is in it, and then be refused.
func refuseNewCode(t *testing.T, store gitstore.Store) (release func(), err error) {
	t.Helper()
	mustWrite(t, store, "create spike", newSpike, titled("spike"))
	t.Cleanup(system.Pretend(true))
	release = inuse.Hold(store.Path(story), math.MaxInt)
	t.Cleanup(release)
	return release, writeInOrder(store, newCode, story)
}

func TestAFolderOfARefusedWriteThatAnotherProgramHoldsForAMomentIsRemoved(t *testing.T) {
	store, _ := sample(t)
	refused := 0
	t.Cleanup(inuse.HoldWhile(store.Path("sample/spikes/K002/data/b"), 3, func() { refused++ }))

	_, err := refuseNewCode(t, store)

	checkRefusedAsInUse(t, err, store.Path(story))
	if refused != 3 {
		t.Errorf("the removal of the folder was refused %d times, want the 3 that another program holds it", refused)
	}
	if _, err := os.Lstat(store.Path("sample/spikes/K002/data")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the code: %v, want none", err)
	}
}

func TestAFolderOfARefusedWriteThatStaysHeldIsNamedAndStopsNoLaterWrite(t *testing.T) {
	store, root := sample(t)
	folder := store.Path("sample/spikes/K002/data/b")
	t.Cleanup(inuse.Hold(folder, math.MaxInt))

	release, err := refuseNewCode(t, store)

	checkRefusedAsInUse(t, err, store.Path(story))
	checkRefusedAsInUse(t, err, folder)
	checkEmptyFolder(t, folder)
	checkStatus(t, root, "")

	release()
	if err := writeInOrder(store, newCode, story); err != nil {
		t.Fatalf("Write() once the story is closed error = %v", err)
	}
	checkContent(t, root, newCode, titled("by xp"))
}

func TestWhatAPersonSavesWhileTheFolderOfARefusedWriteIsWaitedForStaysAndEndsTheWait(t *testing.T) {
	const folder = "sample/spikes/K002/data/b"
	for name, saved := range map[string]string{"in it": folder + "/mine.txt", "in its place": folder} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			t.Cleanup(inuse.HoldWhile(store.Path(folder), math.MaxInt, func() {
				if saved == folder {
					_ = os.Remove(store.Path(folder))
				}
				saves(t, store.Path(saved), "mine\n")()
			}))

			_, err := refuseNewCode(t, store)

			checkRefusedAsInUse(t, err, store.Path(story))
			if strings.Contains(err.Error(), store.Path(folder)+" ") {
				t.Errorf("Write() error = %v, want nothing of a folder that is of the person now", err)
			}
			checkContent(t, root, saved, "mine\n")
		})
	}
}

func TestTheNoticesThatAnotherProgramOpensForAMomentOnWindowsDoNotStopTheJoin(t *testing.T) {
	here, _ := withSomethingToTell(t)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.Hold(filepath.Join(here.root, ".git", "xp-notices"), 3))

	here.mustSync(t)

	checkUntold(t, here)
}

func TestTheNoticesThatAnotherProgramKeepsOpenOnWindowsLeaveTheJoinToTheNextCommand(t *testing.T) {
	here, _ := withSomethingToTell(t)
	t.Cleanup(system.Pretend(true))
	notices := filepath.Join(here.root, ".git", "xp-notices")
	release := inuse.Hold(notices, math.MaxInt)

	out := here.Sync()

	want := notices + " is in use by another program, so the join of what another host wrote stopped midway, and what it changed " +
		"stays; once it is closed, the next command of xp finishes it"
	if out.Reason != want {
		t.Errorf("Sync() = %+v, want %q", out, want)
	}
	checkContent(t, here.root, "sample/stories/S003.md", titled("from desk"))

	release()
	here.mustSync(t)
	checkUntold(t, here)
}

func TestWhatXPKeepsOfTheExchangeAndAnotherProgramHasOpenIsNamedWithoutDenyingWhatWasSent(t *testing.T) {
	here, _, _ := twoHosts(t)
	mustWrite(t, here.Store, "change", story, titled("from here"))
	t.Cleanup(system.Pretend(true))
	state := filepath.Join(here.root, ".git", "xp-exchange")
	t.Cleanup(inuse.Hold(state, math.MaxInt))

	out := here.Sync()

	if want := state + " is in use by another program"; out.Sent != 1 || out.Reason != want {
		t.Errorf("Sync() = %+v, want one commit sent and %q", out, want)
	}
}

func TestOnWindowsARecordThatCannotBeReadForAMomentBeforeTheFirstTryIsWrittenOnceItCan(t *testing.T) {
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	denied := gitstore.DenyTheNextLook(t, store.Path(story))

	if err := writeBoth(store); err != nil || !denied() {
		t.Fatalf("Write() error = %v, and the look was denied: %t; want none, and true", err, denied())
	}

	checkContent(t, root, story, before+"\nchanged\n")
	checkStatus(t, root, "")
	noFileWrittenFor(t, root)
}

func TestOnWindowsTheUndoOfANewRecordThatCannotBeReadForAMomentRemovesItOnceItCan(t *testing.T) {
	const created = "sample/stories/S002.md"
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	denied := func() bool { return false }
	beforeTheCommitOfXP(t, func(*standin.Call) standin.Then {
		denied = gitstore.DenyTheNextLook(t, store.Path(created))
		return standin.Exit(1)
	})

	if err := write(store, "create", created, titled("new")); err == nil || !denied() {
		t.Fatalf("Write() error = %v, and the look was denied: %t; want the failure of git, and true", err, denied())
	}

	if _, err := os.Lstat(store.Path(created)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the new record: %v, want none", err)
	}
	checkStatus(t, root, "")
}

func TestWhatAPersonPutsInThePlaceOfANewRecordIsNotSaidAsAFailureOfItsUndo(t *testing.T) {
	for name, place := range map[string]string{"a folder": newSpike, "a file where its folder was": filepath.Dir(newSpike)} {
		t.Run(name, func(t *testing.T) {
			store, _ := sample(t)
			mine := store.Path(place)
			beforeTheCommitOfXP(t, func(*standin.Call) standin.Then {
				put := func() error { return os.WriteFile(mine, []byte("mine\n"), 0o600) }
				if place == newSpike {
					put = func() error { return os.Mkdir(mine, 0o700) }
				}
				if err := errors.Join(os.RemoveAll(mine), put()); err != nil {
					t.Error(err)
				}
				return standin.Exit(1)
			})

			err := write(store, "create", newSpike, titled("new"))

			if err == nil || strings.Contains(err.Error(), store.Path(newSpike)) {
				t.Errorf("Write() error = %v, want the failure of git, and nothing of the record", err)
			}
			if _, err := os.Lstat(mine); err != nil {
				t.Errorf("what the person put there: %v, want it as it was", err)
			}
		})
	}
}
