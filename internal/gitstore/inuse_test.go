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
			{Path: "sample/project.md", Content: []byte("---\ntitle: changed\n---\n")},
			{Path: story, Content: []byte(before + "\nchanged\n")},
		}}, nil
	}, noAnswer)
}

func noFileWrittenFor(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(root, ".git", "xp-new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file written for the record: %v, want none", err)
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
			checkCommits(t, root, "create story A sample/it01/S001.md")
			checkStatus(t, root, "")
			noFileWrittenFor(t, root)

			release()
			if err := writeBoth(store); err != nil {
				t.Fatalf("Write() once the record is closed error = %v", err)
			}
			checkContent(t, root, story, before+"\nchanged\n")
			checkCommits(t, root, "edit both M sample/it01/S001.md M sample/project.md")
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

	if !strings.Contains(out.Reason, here.Path(story)+" is in use by another program, so nothing was written; try again") {
		t.Errorf("Sync() = %+v, want the record that is in use named", out)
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
	mustWrite(t, there.Store, "create", "sample/it01/S003.md", titled("three from there"))
	there.mustExchange(t)
	t.Run("killed", func(t *testing.T) {
		gittest.BeforeGit(t, "read-tree -i -m", standin.KillTheCaller)
		if err := syncProcess(here, remote).Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})
	if !here.has("sample/it01/S003.md") {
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
	checkContent(t, here.root, "sample/it01/S003.md", titled("three from there"))
	checkStatus(t, here.root, "")
}

func TestARecordThatAnotherProgramOpensForAMomentOnWindowsIsRemovedAndMoved(t *testing.T) {
	store, root := sample(t)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.Hold(store.Path(story), 3))
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	t.Cleanup(inuse.Hold(store.Path("sample/it01/S002.md"), 3))

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, story)
		_, _ = fs.ReadFile(tree, "sample/it01/S002.md")
		return gitstore.Change{Message: "remove and move", Removed: []string{story},
			Moves: []records.Move{{From: "sample/it01/S002.md", To: "sample/it01/S003.md"}}}, nil
	}, noAnswer)

	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkContent(t, root, "sample/it01/S003.md", before)
	checkCommits(t, root, "remove and move D sample/it01/S001.md D sample/it01/S002.md A sample/it01/S003.md")
}
