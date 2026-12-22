package gitstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// manyAtOnce moves two records, takes a file out of one of them and puts new ones in folders that do not exist.
func manyAtOnce(tree fs.FS) (gitstore.Change, error) {
	_, err := fs.ReadFile(tree, "sample/it01/K002/old/main.go")
	return gitstore.Change{
		Message: "many",
		Moves:   []records.Move{{From: story, To: "sample/it02/S001.md"}, {From: "sample/it01/K002", To: "sample/it02/K002"}},
		Removed: []string{"sample/it02/K002/old/main.go"},
		Files: []records.File{
			{Path: "sample/it02/K002/src/a/main.go", Content: []byte("new")},
			{Path: "sample/it01/K003/README.md", Content: []byte(spikeText)}, {Path: "sample/it01/K003/src/main.go", Content: []byte("new")},
		},
	}, err
}

func twoIterationsWithASpike(t *testing.T) (gitstore.Store, string) {
	t.Helper()
	store, root := sample(t)
	mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	mustWrite(t, store, "create spike", "sample/it01/K002/README.md", spikeText)
	mustWrite(t, store, "code", "sample/it01/K002/old/main.go", "old")
	return store, root
}

func TestManyMovesRemovalsAndNewFoldersAreOneCommit(t *testing.T) {
	for name, ignored := range map[string]string{"committed": "", "ignored by the person": "*.md\n"} {
		t.Run(name, func(t *testing.T) {
			store, root := twoIterationsWithASpike(t)
			byHand(t, root, ".gitignore", ignored)

			if err := store.Write("sample", manyAtOnce, noAnswer); err != nil {
				t.Fatalf("Write() error = %v", err)
			}

			checkCommits(t, root, "many D sample/it01/K002/README.md D sample/it01/K002/old/main.go "+
				"A sample/it01/K003/README.md A sample/it01/K003/src/main.go D "+story+
				" A sample/it02/K002/README.md A sample/it02/K002/src/a/main.go A sample/it02/S001.md")
			if _, err := os.Stat(store.Path("sample/it02/K002/old")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the folder of the file that was removed: %v, want none", err)
			}
		})
	}
}

func TestManyChangesThatGitRefusesAreAllTakenBack(t *testing.T) {
	store, root := twoIterationsWithASpike(t)

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		change, err := manyAtOnce(tree)
		// No command takes this message.
		change.Message = "a\x00b"
		return change, err
	}, noAnswer)

	if err == nil {
		t.Error("Write() error = nil, want the failure of git")
	}
	checkStatus(t, root, "")
	checkContent(t, root, "sample/it01/K002/old/main.go", "old")
	if _, err := os.Stat(store.Path("sample/it01/K003")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the new folder: %v, want none", err)
	}
}

func TestAFileToRemoveThatChangedMeanwhileIsAskedAgain(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	refusal, asked := errors.New("asked again"), 0

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		if asked++; asked == 2 {
			return gitstore.Change{}, refusal
		}
		change, err := manyAtOnce(tree)
		byHand(t, root, "sample/it01/K002/old/main.go", "by hand")
		return change, err
	}, noAnswer)

	if !errors.Is(err, refusal) {
		t.Errorf("Write() error = %v, want it to ask again", err)
	}
	checkContent(t, root, "sample/it01/K002/old/main.go", "by hand")
	checkContent(t, root, story, before)
}

func TestAFileThatBecomesExecutableAloneIsAChangeAndIsTakenBackWhenGitRefusesIt(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		store, root := twoIterationsWithASpike(t)
		asOnTheSystem(t, root)
		const script = "sample/it01/K002/old/main.go"
		becomes := func(message string) error {
			return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				content, err := fs.ReadFile(tree, script)
				return gitstore.Change{Message: message, Files: []records.File{{Path: script, Content: content, Executable: new(true)}}}, err
			}, noAnswer)
		}
		// Windows keeps the mode in the index of git alone.
		mode := func() string {
			info, err := os.Stat(store.Path(script))
			if err != nil {
				t.Fatal(err)
			}
			staged, _, _ := strings.Cut(gittest.Git(t, root, "ls-files", "--stage", ofRepository+script), " ")
			if system.Windows() {
				return staged
			}
			return fmt.Sprintf("%s %o", staged, info.Mode().Perm())
		}
		was := mode()

		// No command takes this message.
		if err := becomes("a\x00b"); err == nil || mode() != was {
			t.Errorf("Write() error = %v, and the file is %v, want the failure of git and the file as it was, %v", err, mode(), was)
		}
		if err := becomes("executable"); err != nil || modeInGit(t, root, script) != "100755" {
			t.Errorf("Write() error = %v, and the file is %v, want it executable", err, mode())
		}
		if info, err := os.Stat(store.Path(script)); !system.Windows() && (err != nil || info.Mode().Perm() != 0o700) {
			t.Errorf("the file is %v (%v), want it executable", info, err)
		}
		checkCommits(t, root, "executable M "+script)
		checkStatus(t, root, "")
	})
}

func TestNothingIsWrittenMovedNorRemovedThroughAFolderThatIsALink(t *testing.T) {
	const linked = "sample/it01/K002/linked"
	for name, change := range map[string]gitstore.Change{
		"a file there":     {Files: []records.File{{Path: linked + "/main.go", Content: []byte("new")}}},
		"a new file":       {Files: []records.File{{Path: linked + "/new.go", Content: []byte("new")}}},
		"a new folder":     {Files: []records.File{{Path: linked + "/a/b/new.go", Content: []byte("new")}}},
		"a file to remove": {Removed: []string{linked + "/main.go"}},
		"a move into it":   {Moves: []records.Move{{From: story, To: linked + "/S001.md"}}},
		"a move out of it": {Moves: []records.Move{{From: linked + "/main.go", To: "sample/it02/main.go"}}},
	} {
		t.Run(name, func(t *testing.T) {
			store, _ := twoIterationsWithASpike(t)
			mine := t.TempDir()
			if err := errors.Join(os.WriteFile(mine+"/main.go", []byte("old"), 0o600), os.Symlink(mine, store.Path(linked))); err != nil {
				t.Fatal(err)
			}

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				change.Message = "through the link"
				_, _ = fs.ReadFile(tree, linked+"/main.go")
				return change, nil
			}, noAnswer)

			if err == nil || !strings.Contains(err.Error(), store.Path(linked)+" is a link") {
				t.Errorf("Write() error = %v, want it to name the link", err)
			}
			if left, err := os.ReadDir(mine); err != nil || len(left) != 1 {
				t.Errorf("the folder of the person has %v (%v), want only main.go", left, err)
			}
			if content, err := os.ReadFile(mine + "/main.go"); string(content) != "old" {
				t.Errorf("the file of the person is %q (%v), want it as it was", content, err)
			}
		})
	}
}

func TestAFileThatTakesThePlaceOfAFolderOrTheOtherWayRoundIsTakenBackWhenGitRefusesIt(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	mustWrite(t, store, "a file", "sample/it01/K002/one", "one")
	for _, places := range [][2]string{{"sample/it01/K002/old/main.go", "sample/it01/K002/old"}, {"sample/it01/K002/one", "sample/it01/K002/one/main.go"}} {
		from, to := places[0], places[1]
		// No command takes the first message.
		for _, message := range []string{"a\x00b", "other place"} {
			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				_, err := fs.ReadFile(tree, from)
				return gitstore.Change{Message: message, Removed: []string{from}, Files: []records.File{{Path: to, Content: []byte("new")}}}, err
			}, noAnswer)

			if refused := err != nil; refused != (message == "a\x00b") {
				t.Errorf("Write() error = %v with the message %q", err, message)
			}
			checkStatus(t, root, "")
			if _, err := os.ReadFile(store.Path(from)); (err == nil) != (message == "a\x00b") {
				t.Errorf("%s after the message %q: %v", from, message, err)
			}
		}
		checkContent(t, root, to, "new")
	}
	checkCommits(t, root, "other place D sample/it01/K002/one A sample/it01/K002/one/main.go")
}

func TestAFileOrAFolderWithANameThatWindowsCannotHaveIsNotCreated(t *testing.T) {
	for file, refused := range map[string]struct{ part, says string }{
		"sample/it01/K002/old/a:b.go":     {"sample/it01/K002/old/a:b.go", `it has ":", which Windows does not allow in a name`},
		"sample/it01/K002/con/main.go":    {"sample/it01/K002/con", "it is CON, a name that Windows keeps for a device"},
		"sample/it01/K002/new./a/main.go": {"sample/it01/K002/new.", "it ends with a dot"},
	} {
		t.Run(file, func(t *testing.T) {
			store, root := twoIterationsWithASpike(t)

			err := write(store, "new code", file, "new")

			says := store.Path(refused.part) + " cannot be created, as " + refused.says
			if err == nil || !strings.Contains(err.Error(), says) || !strings.Contains(err.Error(), "nothing was changed") {
				t.Errorf("Write() error = %v, want it to say %q", err, says)
			}
			checkStatus(t, root, "")
		})
	}
}

func TestAFileWithANameThatWindowsCannotHaveIsStillWrittenWhereItIs(t *testing.T) {
	if system.Windows() {
		t.Skip("Windows cannot have the file at all")
	}
	store, root := twoIterationsWithASpike(t)
	byHand(t, root, "sample/it01/K002/old/a:b.go", "by hand")
	mustWrite(t, store, "commits it", story, before+"1\n")

	mustWrite(t, store, "changes it", "sample/it01/K002/old/a:b.go", "changed")

	checkCommits(t, root, "changes it M sample/it01/K002/old/a:b.go")
}
