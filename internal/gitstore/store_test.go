package gitstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const (
	story  = "sample/it01/S001.md"
	before = "---\ntitle: a\nstatus: pending\n---\n\n## Acceptance criteria\n\na\n"

	spikeText = "---\ntitle: a\nstatus: pending\ntime_box: 2h\n---\n\n## Uncertainties\n\na\n"
)

func newStore(t *testing.T) (gitstore.Store, string) {
	t.Helper()
	root := filepath.Join(gittest.IsolateFromTheUser(t), "records")
	return gitstore.New(root, "acme/repo", ""), root
}

func noAnswer(fs.FS) error { return nil }

func write(store gitstore.Store, message, path, content string) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, path)
		return gitstore.Change{Message: message, Files: []records.File{{Path: path, Content: []byte(content)}}}, nil
	}, noAnswer)
}

func mustWrite(t *testing.T, store gitstore.Store, message, path, content string) {
	t.Helper()
	if err := write(store, message, path, content); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
}

// It is the folder after three commits: a project, an iteration and a story.
func sample(t *testing.T) (gitstore.Store, string) {
	t.Helper()
	store, root := newStore(t)
	mustWrite(t, store, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, store, "create iteration", "sample/it01/iteration.md", "---\ntitle: a\nstatus: open\n---\n")
	mustWrite(t, store, "create story", story, before)
	return store, root
}

func byHand(t *testing.T, root, path, content string) {
	t.Helper()
	file := filepath.Join(root, "acme/repo", path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func checkContent(t *testing.T, root, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(filepath.Join(root, "acme/repo", path)); err != nil || string(got) != want {
		t.Errorf("%s = %q (%v), want %q", path, got, err, want)
	}
}

// The newest comes first, each as its subject and the paths it changed.
func commits(t *testing.T, root string) []string {
	t.Helper()
	log := gittest.Git(t, root, "log", "--no-renames", "--name-status", "--format=%x00%s")
	var all []string
	for commit := range strings.SplitSeq(strings.TrimPrefix(log, "\x00"), "\x00") {
		all = append(all, strings.Join(strings.Fields(strings.ReplaceAll(commit, "acme/repo/", "")), " "))
	}
	return all
}

func checkCommits(t *testing.T, root string, want ...string) {
	t.Helper()
	if got := commits(t, root); strings.Join(got[:min(len(got), len(want))], "\n") != strings.Join(want, "\n") {
		t.Errorf("commits =\n%s\nwant first\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func checkStatus(t *testing.T, root, want string) {
	t.Helper()
	if got := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all"); got != want {
		t.Errorf("git status = %q, want %q", got, want)
	}
}

func TestTheFirstWriteCreatesARepositoryWithTheFilesInSightAndEachWriteIsACommit(t *testing.T) {
	_, root := sample(t)

	checkContent(t, root, story, before)
	checkCommits(t, root, "create story A "+story, "create iteration A sample/it01/iteration.md", "create project A sample/project.md")
	checkStatus(t, root, "")
	if branch := gittest.Git(t, root, "branch", "--show-current"); branch != "main\n" {
		t.Errorf("branch = %q, want main", branch)
	}
}

func TestAWriteCommitsOnlyItsPathsAndLeavesWhatElseIsInTheFolderAlone(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, "sample/xp.db", "old")
	byHand(t, root, "sample/it01/notes.md", "mine")
	byHand(t, root, "sample/it01/staged.md", "staged")
	byHand(t, root, "other/project.md", "---\n---\n")
	gittest.Git(t, root, "add", "acme/repo/sample/it01/staged.md")
	was := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all")

	mustWrite(t, store, "change story", story, strings.Replace(before, "title: a", "title: b", 1))

	checkCommits(t, root, "change story M "+story, "create story A "+story)
	checkStatus(t, root, was)
	checkContent(t, root, "sample/xp.db", "old")
}

func TestWhatWasChangedByHandIsCommittedApartBeforeTheWriteThatReadsIt(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	mustWrite(t, store, "create story", "sample/it01/S003.md", before)
	edited := strings.Replace(before, "title: a", "title: by hand", 1)
	byHand(t, root, story, edited)
	byHand(t, root, "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	if err := os.Rename(store.Path("sample/it01/S003.md"), store.Path("sample/it02/S003.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(store.Path("sample/it01/S002.md")); err != nil {
		t.Fatal(err)
	}

	var read string
	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		content, err := fs.ReadFile(tree, story)
		read = string(content)
		return gitstore.Change{Message: "finish", Files: []records.File{{Path: story, Content: append(content, "more\n"...)}}}, err
	}, noAnswer)

	if err != nil || read != edited {
		t.Fatalf("Write() = %v, from %q, want it from %q", err, read, edited)
	}
	checkContent(t, root, story, edited+"more\n")
	checkCommits(t, root, "finish M "+story,
		"sample it02: S003, iteration.md changed by hand D sample/it01/S003.md A sample/it02/S003.md A sample/it02/iteration.md",
		"sample it01: S001, S002 changed by hand M "+story+" D sample/it01/S002.md")
	checkStatus(t, root, "")
}

func TestABrokenRecordChangedByHandWaitsAndStopsNoOther(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create spike", "sample/it01/K002/README.md", spikeText)
	byHand(t, root, "sample/it01/K002/README.md", "broken")
	byHand(t, root, "sample/it01/K002/main.go", "package main")
	byHand(t, root, "sample/it01/S003.md", "---\ntitle: a\n---\n")
	byHand(t, root, "sample/it01/S004.md", before)
	byHand(t, root, "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	if err := os.Rename(store.Path(story), store.Path("sample/it02/S001.md")); err != nil {
		t.Fatal(err)
	}
	byHand(t, root, "sample/it02/S001.md", "broken")

	mustWrite(t, store, "change project", "sample/project.md", "---\nlanguage:\n---\n")

	checkCommits(t, root, "change project M sample/project.md",
		"sample it02: iteration.md changed by hand A sample/it02/iteration.md", "sample it01: S004 changed by hand A sample/it01/S004.md", "create spike A sample/it01/K002/README.md")
	checkStatus(t, root, " M acme/repo/sample/it01/K002/README.md\n D acme/repo/sample/it01/S001.md\n?? acme/repo/sample/it01/K002/main.go\n"+
		"?? acme/repo/sample/it01/S003.md\n?? acme/repo/sample/it02/S001.md\n")
}

func TestWhatAPersonTookOutOrMovedWithGitIsCommittedAsWhatIsDoneWithoutIt(t *testing.T) {
	const second, code = "acme/repo/sample/it01/S002.md", "acme/repo/sample/it01/K003/main.go"
	for name, test := range map[string]struct {
		command []string
		want    string
	}{
		"rm": {[]string{"rm", "--quiet", second}, "sample it01: S002 changed by hand D sample/it01/S002.md"},
		"mv": {
			[]string{"mv", second, "acme/repo/sample/it02/S002.md"},
			"sample it02: S002 changed by hand D sample/it01/S002.md A sample/it02/S002.md",
		},
		"mv of a spike": {
			[]string{"mv", "acme/repo/sample/it01/K003", "acme/repo/sample/it02/K003"},
			"sample it02: K003 changed by hand D sample/it01/K003/README.md D sample/it01/K003/main.go A sample/it02/K003/README.md A sample/it02/K003/main.go",
		},
		"rm of code": {[]string{"rm", "--quiet", code}, "sample it01: K003 changed by hand D sample/it01/K003/main.go"},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			mustWrite(t, store, "create story", "sample/it01/S002.md", before)
			mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
			byHand(t, root, "sample/it01/K003/README.md", spikeText)
			byHand(t, root, "sample/it01/K003/main.go", "package main")
			mustWrite(t, store, "change story", story, before+"more\n")
			gittest.Git(t, root, test.command...)

			mustWrite(t, store, "change story", story, before)

			checkCommits(t, root, "change story M "+story, test.want)
			checkStatus(t, root, "")
		})
	}
}

func TestTheCodeOfASpikeGoesWithItExceptWhatThePersonIgnores(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, "sample/it01/K002/README.md", spikeText)
	byHand(t, root, "sample/it01/K002/lib/main.go", "package main")
	byHand(t, root, "sample/it01/K002/out.bin", "built")
	byHand(t, root, ".gitignore", "*.bin\n")
	gittest.Git(t, store.Path(), "init", "--quiet", "sample/it01/K002/another")
	byHand(t, root, "sample/it01/K002/another/a.txt", "of another repository")

	mustWrite(t, store, "change story", story, before+"more\n")

	checkCommits(t, root, "change story M "+story,
		"sample it01: K002 changed by hand A sample/it01/K002/README.md A sample/it01/K002/lib/main.go")
	checkStatus(t, root, "?? acme/repo/.gitignore\n?? acme/repo/sample/it01/K002/another/\n")
}

func TestEachSpikeAndTheFileOfTheProjectChangedByHandHaveACommitOfTheirOwn(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	mustWrite(t, store, "create spike", "sample/it01/K002/README.md", spikeText)
	mustWrite(t, store, "create spike", "sample/it01/K003/README.md", spikeText)
	byHand(t, root, "sample/it01/K002/main.go", "package main")
	byHand(t, root, "sample/it01/K003/README.md", spikeText+"more\n")
	byHand(t, root, story, before+"more\n")
	byHand(t, root, "sample/project.md", "---\n---\nMore.\n")
	if err := os.Rename(store.Path("sample/it01/K002"), store.Path("sample/it02/K002")); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, store, "finish", story, before)

	checkCommits(t, root, "finish M "+story,
		"sample it02: K002 changed by hand D sample/it01/K002/README.md A sample/it02/K002/README.md A sample/it02/K002/main.go",
		"sample it01: K003 changed by hand M sample/it01/K003/README.md",
		"sample it01: S001 changed by hand M "+story,
		"sample: project.md changed by hand M sample/project.md")
	checkStatus(t, root, "")
}

func TestWhatThePersonCommittedIsNotCommittedAgainAndAReadCommitsNothing(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, story, before+"by hand\n")
	if err := store.Read(func(tree fs.FS) error { _, err := fs.ReadFile(tree, story); return err }); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, root, " M acme/repo/"+story+"\n")
	gittest.Git(t, root, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--all", "--message", "mine")

	mustWrite(t, store, "change story", story, before+"more\n")

	checkCommits(t, root, "change story M "+story, "mine M "+story, "create story A "+story)
}

func TestARecordThatThePersonIgnoresIsStillWritten(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, ".gitignore", "*.md\n")
	byHand(t, root, "sample/it01/S002.md", before)

	mustWrite(t, store, "change story", "sample/it01/S002.md", before+"more\n")
	byHand(t, root, "sample/it01/S004.md", before)
	if err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		content, err := fs.ReadFile(tree, "sample/it01/S004.md")
		return gitstore.Change{
			Message: "move", Moves: []records.Move{{From: "sample/it01/S004.md", To: "sample/S004.md"}},
			Files: []records.File{{Path: "sample/S004.md", Content: append(content, "more\n"...)}},
		}, err
	}, noAnswer); err != nil {
		t.Fatalf("Write() of a move error = %v", err)
	}
	mustWrite(t, store, "create story", "sample/it01/S003.md", before)

	checkCommits(t, root, "create story A sample/it01/S003.md", "move A sample/S004.md D sample/it01/S004.md",
		"sample it01: S004 changed by hand A sample/it01/S004.md",
		"change story M sample/it01/S002.md", "sample it01: S002 changed by hand A sample/it01/S002.md", "create story A "+story)
}

func TestARecordTakenOutOfTheIndexByHandIsStillWritten(t *testing.T) {
	store, root := sample(t)
	gittest.Git(t, root, "rm", "--cached", "--quiet", "acme/repo/"+story)
	byHand(t, root, "sample/it01/S002.md", before)
	gittest.Git(t, root, "add", "acme/repo/sample/it01/S002.md")
	if err := os.Remove(filepath.Join(root, "acme/repo/sample/it01/S002.md")); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, store, "change story", story, before+"more\n")

	checkCommits(t, root, "change story M "+story, "create story A "+story)
	checkStatus(t, root, "")
}

func TestARecordSavedByHandWhileItIsWrittenIsNotLost(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, "sample/it01/notes.md", "staged")
	gittest.Git(t, root, "add", "acme/repo/sample/it01/notes.md")
	asked := 0

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		content, err := fs.ReadFile(tree, story)
		if asked++; asked == 1 {
			byHand(t, root, story, before+"by hand\n")
		}
		return gitstore.Change{Message: "finish", Files: []records.File{{Path: story, Content: append(content, "by xp\n"...)}}}, err
	}, noAnswer)

	if err != nil || asked != 2 {
		t.Fatalf("Write() = %v after asking %d times, want it to ask again", err, asked)
	}
	checkContent(t, root, story, before+"by hand\nby xp\n")
	checkStatus(t, root, "A  acme/repo/sample/it01/notes.md\n")
	checkCommits(t, root, "finish M "+story, "sample it01: S001 changed by hand M "+story)
}

func TestTheContentAChangeWasBuiltFromIsTheFirstThatWasRead(t *testing.T) {
	store, root := sample(t)
	asked := 0

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		content, first := fs.ReadFile(tree, story)
		if asked++; asked == 1 {
			byHand(t, root, story, before+"by hand\n")
		}
		_, second := fs.ReadFile(tree, story)
		return gitstore.Change{Message: "finish", Files: []records.File{{Path: story, Content: append(content, "by xp\n"...)}}}, errors.Join(first, second)
	}, noAnswer)

	if err != nil || asked != 2 {
		t.Errorf("Write() = %v after asking %d times, want it to ask again", err, asked)
	}
	checkContent(t, root, story, before+"by hand\nby xp\n")
}

func TestWhatAPersonPutsOrTakesOutWhileItIsWrittenIsNotUndone(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	mustWrite(t, store, "create spike", "sample/it01/K002/README.md", spikeText)
	refusal := errors.New("what the plan read is not there any more")
	for name, test := range map[string]struct {
		meanwhile func() error
		change    gitstore.Change
	}{
		"a spike taken out": {
			func() error { return os.RemoveAll(store.Path("sample/it01/K002")) },
			gitstore.Change{Files: []records.File{{Path: "sample/it01/K002/README.md", Content: []byte("by xp")}}},
		},
		"a story put where another moves to": {
			func() error { return os.WriteFile(store.Path("sample/it02/S001.md"), []byte("by hand"), 0o600) },
			gitstore.Change{Moves: []records.Move{{From: story, To: "sample/it02/S001.md"}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				if asked++; asked == 2 {
					return gitstore.Change{}, refusal
				}
				_, _ = fs.ReadFile(tree, "sample/it01/K002/README.md")
				return test.change, test.meanwhile()
			}, noAnswer)

			if !errors.Is(err, refusal) {
				t.Errorf("Write() error = %v, want it to ask again", err)
			}
		})
	}
	checkContent(t, root, story, before)
	checkContent(t, root, "sample/it02/S001.md", "by hand")
	if _, err := os.Stat(store.Path("sample/it01/K002")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the spike: %v, want it still out", err)
	}
}

func TestAWriteThatChangesNothingMakesNoCommit(t *testing.T) {
	store, root := sample(t)

	mustWrite(t, store, "the same", story, before)
	refusal := errors.New("refused")
	if err := store.Write("sample", func(fs.FS) (gitstore.Change, error) { return gitstore.Change{}, refusal }, noAnswer); !errors.Is(err, refusal) {
		t.Errorf("Write() error = %v, want the refusal", err)
	}

	checkCommits(t, root, "create story A "+story)
}

func TestEachCommitHasAMarkOfItsOwn(t *testing.T) {
	_, root := sample(t)

	marks := map[string]bool{}
	for mark := range strings.FieldsSeq(gittest.Git(t, root, "log", "--format=%(trailers:key=Xp-Write,valueonly)")) {
		marks[mark] = true
	}

	if len(marks) != 4 {
		t.Errorf("marks = %v, want one for each of the four commits", marks)
	}
}

func TestAMoveTakesTheFolderWholeAndCommitsWhatWasInTheRepository(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	mustWrite(t, store, "create spike", "sample/it01/K002/README.md", before)
	byHand(t, root, "sample/it01/K002/main.go", "package main")
	gittest.Git(t, root, "add", "--all")
	gittest.Git(t, root, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--message", "code")
	byHand(t, root, ".gitignore", "out.txt\n")
	byHand(t, root, "sample/it01/K002/out.txt", "ignored")

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		content, err := fs.ReadFile(tree, "sample/it01/K002/README.md")
		return gitstore.Change{
			Message: "move", Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}},
			Files: []records.File{{Path: "sample/it02/K002/README.md", Content: append(content, "more\n"...)}},
		}, err
	}, noAnswer)

	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkContent(t, root, "sample/it02/K002/README.md", before+"more\n")
	checkCommits(t, root, "move D sample/it01/K002/README.md D sample/it01/K002/main.go A sample/it02/K002/README.md A sample/it02/K002/main.go")
	checkStatus(t, root, "?? acme/repo/.gitignore\n")
	checkContent(t, root, "sample/it02/K002/out.txt", "ignored")
}

func TestAWriteThatGitRefusesLeavesTheFilesAndTheIndexAsTheyWere(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	for name, change := range map[string]gitstore.Change{
		"a new folder": {Files: []records.File{{Path: "sample/it03/iteration.md", Content: []byte("new")}}},
		"a move": {
			Moves: []records.Move{{From: story, To: "sample/it02/S001.md"}},
			Files: []records.File{{Path: "sample/it02/S001.md", Content: []byte("moved")}, {Path: "sample/project.md", Content: []byte("changed")}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			// No command takes this message, and it is given only after the files were written.
			change.Message = "a\x00b"

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				for _, path := range []string{story, "sample/project.md"} {
					if _, err := fs.ReadFile(tree, path); err != nil {
						return gitstore.Change{}, err
					}
				}
				return change, nil
			}, noAnswer)

			if err == nil {
				t.Error("Write() error = nil, want the failure of git")
			}
			checkContent(t, root, story, before)
			checkContent(t, root, "sample/project.md", "---\n---\n")
			checkStatus(t, root, "")
			if _, err := os.Stat(store.Path("sample/it03")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the folder of the new iteration: %v, want none", err)
			}
		})
	}
}

// What the play does comes after xp wrote the files and before its git commits them.
func beforeTheCommitOfXP(t *testing.T, play standin.Play) {
	t.Helper()
	gittest.BeforeGit(t, "commit --quiet --only", play)
}

// savedByAPerson is a play that writes the files as a person does meanwhile, and makes git refuse the commit.
func savedByAPerson(t *testing.T, files ...string) standin.Play {
	return func(*standin.Call) standin.Then {
		for _, file := range files {
			if err := os.WriteFile(file, []byte("mine\n"), 0o600); err != nil {
				t.Error(err)
			}
		}
		return standin.Exit(1)
	}
}

func TestTheUndoOfARefusedWriteLeavesWhatAPersonSavedMeanwhile(t *testing.T) {
	const created = "sample/it02/iteration.md"
	store, root := sample(t)
	beforeTheCommitOfXP(t, savedByAPerson(t, store.Path(story), store.Path(created)))

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, first := fs.ReadFile(tree, story)
		_, project := fs.ReadFile(tree, "sample/project.md")
		return gitstore.Change{Message: "refused", Files: []records.File{
			{Path: story, Content: []byte("by xp")}, {Path: created, Content: []byte("by xp")}, {Path: "sample/project.md", Content: []byte("by xp")},
		}}, errors.Join(first, project)
	}, noAnswer)

	if err == nil {
		t.Error("Write() error = nil, want the failure of git")
	}
	checkContent(t, root, story, "mine\n")
	checkContent(t, root, created, "mine\n")
	checkContent(t, root, "sample/project.md", "---\n---\n")
}

func TestTheUndoOfARefusedMoveLeavesWhatAPersonPutInItsOldPlace(t *testing.T) {
	store, root := sample(t)
	beforeTheCommitOfXP(t, savedByAPerson(t, store.Path(story)))

	err := store.Write("sample", func(fs.FS) (gitstore.Change, error) {
		return gitstore.Change{Message: "refused", Moves: []records.Move{{From: story, To: "sample/it01/S009.md"}}}, nil
	}, noAnswer)

	if err == nil {
		t.Error("Write() error = nil, want the failure of git")
	}
	checkContent(t, root, story, "mine\n")
	checkContent(t, root, "sample/it01/S009.md", before)
}

func TestAChangeThatAPersonCommittedFirstIsWritten(t *testing.T) {
	for name, changedByHand := range map[string]bool{"of xp": false, "by hand": true} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			if changedByHand {
				byHand(t, root, story, before+"by hand\n")
			}
			beforeTheCommitOfXP(t, func(*standin.Call) standin.Then {
				// A person commits with the environment of the test, and not with the one that xp gives its git.
				person := exec.Command("git", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--all", "--message", "mine")
				person.Dir = root
				if output, err := person.CombinedOutput(); err != nil {
					t.Errorf("the commit of the person: %v\n%s", err, output)
				}
				return standin.GoOn
			})

			err := write(store, "change", "sample/project.md", "---\nlanguage:\n---\n")

			if err != nil {
				t.Errorf("Write() error = %v, want it written", err)
			}
			checkContent(t, root, "sample/project.md", "---\nlanguage:\n---\n")
			want := []string{"mine M sample/project.md", "create story A " + story}
			if changedByHand {
				want = []string{"mine M sample/project.md", "mine M " + story, "create story A " + story}
			}
			checkCommits(t, root, want...)
			checkStatus(t, root, "")
		})
	}
}

func TestGitDecidesWhenToCleanTheRepositoryAfterAWrite(t *testing.T) {
	store, root := sample(t)
	packs := func() int {
		found, err := filepath.Glob(filepath.Join(root, ".git", "objects", "pack", "*.pack"))
		if err != nil {
			t.Fatal(err)
		}
		return len(found)
	}
	gittest.Git(t, root, "repack", "--quiet")
	mustWrite(t, store, "change", story, before+"one\n")
	gittest.Git(t, root, "repack", "--quiet")
	mustWrite(t, store, "change", story, before+"two\n")
	if packs() != 2 {
		t.Fatalf("%d packs, want the 2 that git finds few", packs())
	}
	gittest.Git(t, root, "config", "gc.autoPackLimit", "1")

	mustWrite(t, store, "change", story, before+"three\n")

	for deadline := time.Now().Add(10 * time.Second); packs() != 1; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d packs, want them joined in one", packs())
		}
	}
	// It ends after it leaves one pack.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(root, ".git", "gc.pid")); err != nil || time.Now().After(deadline) {
			break
		}
	}
	gittest.Git(t, root, "fsck", "--strict")
}

func TestNoWriteWaitsForTheCleaning(t *testing.T) {
	store, root := sample(t)
	// With a setting of its own, git decides at each write whether to clean.
	gittest.Git(t, root, "config", "gc.auto", "1")
	// The writes start many programs, each slower on a busy Windows: a write that waited is told by a bound far from
	// them and from the life of what the cleaning left, which the test kills when it ends.
	const lasts, waited = time.Minute, 20 * time.Second
	started := filepath.Join(t.TempDir(), "started")
	gittest.BeforeGit(t, "gc --auto", func(call *standin.Call) standin.Then {
		// As the cleaning of git does, it leaves at work a process that holds all that git was handed but its output.
		call.LeaveBehind(standin.Left{For: lasts, Detached: true})
		return standin.Touch(started)(call)
	})
	start := time.Now()

	mustWrite(t, store, "change", story, before+"one\n")
	mustWrite(t, store, "change", story, before+"two\n")

	if took := time.Since(start); took > waited {
		t.Errorf("the writes took %v, want none to wait", took)
	}
	if _, err := os.Stat(started); err != nil {
		t.Errorf("the cleaning did not start: %v", err)
	}
}

func TestTheConfigurationOfThePersonDoesNotDisturb(t *testing.T) {
	store, root := newStore(t)
	home := gittest.Home()
	hooks := filepath.Join(home, "template", "hooks")
	// git reads a \ in a value as an escape, and takes a path of Windows with forward slashes.
	inGit := filepath.ToSlash
	config := "[commit]\n\tgpgSign = true\n\ttemplate = /nowhere\n[gpg]\n\tprogram = false\n[core]\n\tautocrlf = true\n\thooksPath = " + inGit(hooks) +
		"\n\tattributesFile = " + inGit(home) + "/attributes\n\texcludesFile = " + inGit(home) + "/ignore\n[init]\n\ttemplateDir = " + inGit(filepath.Dir(hooks)) +
		"\n\tdefaultBranch = trunk\n[status]\n\tshowUntrackedFiles = no\n[user]\n\tuseConfigOnly = true\n"
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	standin.Program(t, filepath.Join(hooks, "pre-commit"), func(*standin.Call) standin.Then { return standin.Exit(1) })
	if err := errors.Join(os.WriteFile(filepath.Join(home, "config"), []byte(config), 0o600),
		os.WriteFile(filepath.Join(home, "ignore"), []byte("*.md\n"), 0o600),
		os.WriteFile(filepath.Join(home, "attributes"), []byte("*.md text eol=lf\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	checkout := gittest.NewCheckout(t, "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "config"))
	t.Setenv("GIT_DIR", filepath.Join(checkout, ".git"))
	t.Setenv("GIT_INDEX_FILE", filepath.Join(checkout, ".git", "index"))

	windows := strings.ReplaceAll(before, "\n", "\r\n")
	mustWrite(t, store, "create project", "sample/project.md", "---\n---\n")
	for _, setting := range [][2]string{{"commit.gpgSign", "true"}, {"gpg.program", "false"}, {"core.hooksPath", hooks}, {"core.autocrlf", "true"}} {
		gittest.Git(t, root, "config", "--file", filepath.Join(root, ".git", "config"), setting[0], setting[1])
	}
	mustWrite(t, store, "create story", story, windows)

	for _, name := range []string{"GIT_DIR", "GIT_INDEX_FILE"} {
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	checkCommits(t, root, "create story A "+story, "create project A sample/project.md")
	if stored := gittest.Git(t, root, "cat-file", "blob", "HEAD:acme/repo/"+story); stored != windows {
		t.Errorf("stored = %q, want the bytes of the file", stored)
	}
	if hooks, err := os.ReadDir(filepath.Join(root, ".git", "hooks")); err == nil {
		t.Errorf("hooks = %v, want none from the template", hooks)
	}
	if log := gittest.Git(t, checkout, "log", "--format=%s"); log != "start\n" {
		t.Errorf("log of the checkout = %q, want nothing of xp", log)
	}
}

func TestWithoutGitTheMessageSaysSoAndNothingIsWritten(t *testing.T) {
	store, root := newStore(t)
	t.Setenv("PATH", t.TempDir())

	err := write(store, "create project", "sample/project.md", "---\n---\n")

	if err == nil || !strings.Contains(err.Error(), "git is not installed") {
		t.Errorf("Write() error = %v, want one that says that git is missing", err)
	}
	if _, err := os.Stat(filepath.Join(root, "acme/repo/sample")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the project: %v, want none", err)
	}
}

func TestARepositoryInAMergeOrOutOfABranchIsNotWritten(t *testing.T) {
	store, root := sample(t)
	merge := filepath.Join(root, ".git", "MERGE_HEAD")
	if err := os.WriteFile(merge, []byte(gittest.Git(t, root, "rev-parse", "HEAD")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := write(store, "change", story, before+"more\n"); err == nil || !strings.Contains(err.Error(), "merge in course") {
		t.Errorf("Write() in a merge error = %v, want it refused", err)
	}
	if err := os.Remove(merge); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, root, "checkout", "--quiet", "--detach")
	if err := write(store, "change", story, before+"more\n"); err == nil || !strings.Contains(err.Error(), "not on a branch") {
		t.Errorf("Write() out of a branch error = %v, want it refused", err)
	}
	checkContent(t, root, story, before)
}

func TestWhileThereAreConflictsNothingIsWrittenAndTheFilesAreNamed(t *testing.T) {
	const author = "-c user.name=a -c user.email=a@example.com "
	for name, conflicting := range map[string]string{
		"revert":    author + "revert HEAD~1",
		"stash pop": "stash pop",
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			mustWrite(t, store, "change", story, before+"one\n")
			byHand(t, root, story, before+"stashed\n")
			gittest.Git(t, root, append(strings.Fields(author), "stash")...)
			mustWrite(t, store, "change", story, before+"two\n")
			command := exec.Command("git", strings.Fields(conflicting)...)
			command.Dir = root
			if output, err := command.CombinedOutput(); err == nil {
				t.Fatalf("no conflict: %s", output)
			}
			marked, err := os.ReadFile(store.Path(story))
			if err != nil || !strings.Contains(string(marked), "<<<<<<<") {
				t.Fatalf("the story = %q (%v), want marks of a conflict", marked, err)
			}

			refused := write(store, "change project", "sample/project.md", "---\nlanguage:\n---\n")
			byHand(t, root, story, before+"two\n")
			gittest.Git(t, root, "add", "acme/repo/"+story)
			after := write(store, "change project", "sample/project.md", "---\nlanguage:\n---\n")

			if refused == nil || !strings.Contains(refused.Error(), store.Path(story)) {
				t.Errorf("Write() error = %v, want it refused with the file in conflict", refused)
			}
			if after != nil {
				t.Errorf("Write() after the conflict was solved error = %v", after)
			}
			checkCommits(t, root, "change project M sample/project.md", "change M "+story, "change M "+story)
		})
	}
}

func TestAConflictInTheRecordsOfAnotherProjectAlsoHoldsTheWrite(t *testing.T) {
	store, root := sample(t)
	const other = "other/repo/sample/project.md"
	blob := strings.TrimSpace(gittest.Git(t, root, "hash-object", "-w", "--", filepath.Join(root, "acme/repo", story)))
	var stages strings.Builder
	for stage := 1; stage <= 3; stage++ {
		fmt.Fprintf(&stages, "100644 %s %d\t%s\n", blob, stage, other)
	}
	update := exec.Command("git", "update-index", "--index-info")
	update.Dir, update.Stdin = root, strings.NewReader(stages.String())
	if output, err := update.CombinedOutput(); err != nil {
		t.Fatalf("git update-index: %v\n%s", err, output)
	}

	err := write(store, "change story", story, before+"one\n")

	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, other)) {
		t.Errorf("Write() error = %v, want it refused with the file in conflict", err)
	}
	checkContent(t, root, story, before)
}

func TestARecordAlmostNamedWaitsWithTheDeletionOfItsRightName(t *testing.T) {
	for name, test := range map[string]struct{ from, to, status string }{
		"a story":                      {story, "sample/it01/S1.md", " D acme/repo/" + story + "\n?? acme/repo/sample/it01/S1.md\n"},
		"a story that moved":           {story, "sample/it02/s001.MD", " D acme/repo/" + story + "\n?? acme/repo/sample/it02/s001.MD\n"},
		"a story out of its iteration": {story, "sample/S001.md", " D acme/repo/" + story + "\n?? acme/repo/sample/S001.md\n"},
		"a spike": {
			"sample/it01/K002", "sample/it01/K2",
			" D acme/repo/sample/it01/K002/README.md\n?? acme/repo/sample/it01/K2/README.md\n",
		},
		"an iteration": {
			"sample/it01", "sample/it1",
			" D acme/repo/sample/it01/K002/README.md\n D acme/repo/" + story + "\n D acme/repo/sample/it01/iteration.md\n" +
				"?? acme/repo/sample/it1/K002/README.md\n?? acme/repo/sample/it1/S001.md\n?? acme/repo/sample/it1/iteration.md\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
			mustWrite(t, store, "create spike", "sample/it01/K002/README.md", spikeText)
			if err := os.Rename(store.Path(test.from), store.Path(test.to)); err != nil {
				t.Fatal(err)
			}
			byHand(t, root, "sample/it02/S003.md", before)

			mustWrite(t, store, "change project", "sample/project.md", "---\nlanguage:\n---\n")

			checkCommits(t, root, "change project M sample/project.md", "sample it02: S003 changed by hand A sample/it02/S003.md", "create spike A sample/it01/K002/README.md")
			checkStatus(t, root, test.status)
		})
	}
}

func TestARecordWithACopyOfAlmostItsNameBesideItGoesOnAsUsual(t *testing.T) {
	for name, copied := range map[string]struct{ file, untracked string }{
		"a story":                         {"sample/it01/S001 copy.md", "?? \"acme/repo/sample/it01/S001 copy.md\"\n"},
		"a story out of any iteration":    {"sample/S001.md", "?? acme/repo/sample/S001.md\n"},
		"an iteration":                    {"sample/it01-old/S001.md", "?? acme/repo/sample/it01-old/S001.md\n"},
		"an iteration that is read first": {"sample/it-01/S001.md", "?? acme/repo/sample/it-01/S001.md\n"},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			byHand(t, root, copied.file, before)
			byHand(t, root, story, before+"by hand\n")

			mustWrite(t, store, "change", story, before+"by xp\n")

			checkCommits(t, root, "change M "+story, "sample it01: S001 changed by hand M "+story, "create story A "+story)
			checkStatus(t, root, copied.untracked)
		})
	}
}

func TestNoWriteGoesOverAChangeByHandThatWaits(t *testing.T) {
	const readme, code = "sample/it01/K002/README.md", "sample/it01/K002/main.go"
	for name, test := range map[string]struct {
		byHand map[string]string
		change gitstore.Change
		waits  string
	}{
		"a broken record": {
			map[string]string{story: "broken"},
			gitstore.Change{Files: []records.File{{Path: story, Content: []byte("by xp")}}}, story,
		},
		"a number given twice": {
			map[string]string{story: before + "by hand\n", "sample/it02/S001.md": before},
			gitstore.Change{Files: []records.File{{Path: story, Content: []byte("by xp")}}}, story,
		},
		"a move": {
			map[string]string{readme: "broken", code: "package main"},
			gitstore.Change{Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}}}, readme,
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
			mustWrite(t, store, "create spike", readme, spikeText)
			for path, content := range test.byHand {
				byHand(t, root, path, content)
			}

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				_, err := fs.ReadFile(tree, story)
				return test.change, err
			}, noAnswer)

			if err == nil || !strings.Contains(err.Error(), store.Path(test.waits)) {
				t.Errorf("Write() error = %v, want it refused with %s", err, test.waits)
			}
			for path, content := range test.byHand {
				checkContent(t, root, path, content)
			}
			checkCommits(t, root, "create spike A "+readme)
		})
	}
}

func TestNoWriteGoesOverWhatXPWouldNeverCommit(t *testing.T) {
	store, root := sample(t)
	for _, file := range []string{"sample/it3/S010.md", "sample/notes.txt"} {
		byHand(t, root, file, "PRECIOUS")

		err := write(store, "change", file, "by xp")

		if err == nil || !strings.Contains(err.Error(), store.Path(file)) {
			t.Errorf("Write() error = %v, want it refused with %s", err, file)
		}
		checkContent(t, root, file, "PRECIOUS")
	}
	checkCommits(t, root, "create story A "+story)
}

func TestNoWriteGoesInAFolderThatIsAnotherRepository(t *testing.T) {
	const readme = "sample/it01/K002/README.md"
	move := gitstore.Change{
		Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}},
		Files: []records.File{{Path: "sample/it02/K002/README.md", Content: []byte("by xp")}},
	}
	for name, test := range map[string]struct {
		folder string
		change gitstore.Change
	}{
		"the spike":                  {"sample/it01/K002", gitstore.Change{Files: []records.File{{Path: readme, Content: []byte("by xp")}}}},
		"the spike that moves":       {"sample/it01/K002", move},
		"the iteration it goes to":   {"sample/it02", move},
		"the folder of the projects": {"", gitstore.Change{Files: []records.File{{Path: readme, Content: []byte("by xp")}}}},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := newStore(t)
			byHand(t, root, readme, spikeText)
			byHand(t, root, "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
			gittest.Git(t, "", "init", "--quiet", store.Path(test.folder))

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				_, err := fs.ReadFile(tree, readme)
				return test.change, err
			}, noAnswer)

			if err == nil || !strings.Contains(err.Error(), store.Path(test.folder)+" is a git repository of its own") {
				t.Errorf("Write() error = %v, want it refused with %s", err, store.Path(test.folder))
			}
			checkContent(t, root, readme, spikeText)
		})
	}
}

func TestARecordCommittedBeforeItsFolderBecameAnotherRepositoryIsStillWritten(t *testing.T) {
	store, root := sample(t)
	const readme = "sample/it01/K002/README.md"
	mustWrite(t, store, "create spike", readme, spikeText)
	gittest.Git(t, "", "init", "--quiet", store.Path("sample/it01/K002"))

	mustWrite(t, store, "change spike", readme, spikeText+"more\n")

	checkCommits(t, root, "change spike M "+readme)
}

func TestWhatAPersonSavesBeforeThePlanReadsItIsCommittedFirst(t *testing.T) {
	store, root := sample(t)
	asked := 0

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		if asked++; asked == 1 {
			byHand(t, root, story, before+"by hand\n")
		}
		_, err := fs.ReadFile(tree, story)
		return gitstore.Change{Message: "change", Files: []records.File{{Path: story, Content: []byte(before + "by xp\n")}}}, err
	}, noAnswer)

	if err != nil {
		t.Errorf("Write() error = %v", err)
	}
	checkCommits(t, root, "change M "+story, "sample it01: S001 changed by hand M "+story, "create story A "+story)
}

func TestACherryPickInCourseIsNamedInTheRefusal(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "change", story, before+"one\n")
	mustWrite(t, store, "change", story, before+"two\n")
	pick := exec.Command("git", "-c", "user.name=a", "-c", "user.email=a@example.com", "cherry-pick", "HEAD~1")
	pick.Dir = root
	if output, err := pick.CombinedOutput(); err == nil {
		t.Fatalf("no conflict: %s", output)
	}
	unsolved := write(store, "change project", "sample/project.md", "---\nlanguage:\n---\n")
	byHand(t, root, story, before+"three\n")
	gittest.Git(t, root, "add", "acme/repo/"+story)

	solved := write(store, "change project", "sample/project.md", "---\nlanguage:\n---\n")

	if unsolved == nil || !strings.Contains(unsolved.Error(), store.Path(story)) {
		t.Errorf("Write() with the conflict error = %v, want it refused with the file", unsolved)
	}
	if solved == nil || !strings.Contains(solved.Error(), "cherry-pick in course") {
		t.Errorf("Write() with the conflict solved error = %v, want it refused for the cherry-pick", solved)
	}
	checkContent(t, root, "sample/project.md", "---\n---\n")
}

func leaveLock(t *testing.T, path string, age time.Duration) {
	t.Helper()
	then := time.Now().Add(-age)
	if err := errors.Join(os.WriteFile(path, nil, 0o600), os.Chtimes(path, then, then)); err != nil {
		t.Fatal(err)
	}
}

func TestTheLocksOfAGitThatWasKilledAreTakenAway(t *testing.T) {
	store, root := sample(t)
	for _, lock := range []string{"index.lock", "HEAD.lock", "config.lock", "refs/heads/main.lock"} {
		leaveLock(t, filepath.Join(root, ".git", lock), time.Minute)
	}

	mustWrite(t, store, "change", story, before+"more\n")

	checkCommits(t, root, "change M "+story)
}

func TestTheFileOfARecordKeepsItsModeAndANewOneIsOfThePersonAlone(t *testing.T) {
	if system.Windows() {
		t.Skip("Windows keeps no such mode; what keeps the records of the person alone there is the folder of their home")
	}
	store, _ := sample(t)
	if err := os.Chmod(store.Path("sample/project.md"), 0o640); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, store, "change", "sample/project.md", "---\nlanguage:\n---\n")

	for path, want := range map[string]fs.FileMode{"sample/project.md": 0o640, story: 0o600, "sample/it01": 0o700 | fs.ModeDir} {
		if info, err := os.Stat(store.Path(path)); err != nil || info.Mode() != want {
			t.Errorf("mode of %s = %v (%v), want %v", path, info.Mode(), err, want)
		}
	}
}

func TestTheRemoteThatIsGivenIsTheOriginAndWithoutOneTheRemotesAreLeftAlone(t *testing.T) {
	without, root := sample(t)
	const first, second = "git@example.com:acme/records.git", "https://example.com/acme/records.git"
	remotes := func() string { return gittest.Git(t, root, "config", "--get-regexp", `^remote\.`) }
	gittest.Git(t, root, "remote", "add", "backup", "/backup")
	const backup = "remote.backup.url /backup\nremote.backup.fetch +refs/heads/*:refs/remotes/backup/*\n"

	mustWrite(t, gitstore.New(root, "acme/repo", first), "write", story, before+"1\n")
	if got, want := remotes(), backup+"remote.origin.url "+first+"\nremote.origin.fetch +refs/heads/*:refs/remotes/origin/*\n"; got != want {
		t.Errorf("remotes = %q, want %q", got, want)
	}

	gittest.Git(t, root, "config", "--add", "remote.origin.url", "/another")
	gittest.Git(t, root, "config", "remote.origin.fetch", "+refs/heads/main:refs/remotes/origin/main")
	mustWrite(t, gitstore.New(root, "acme/repo", second), "write", story, before+"2\n")
	want := backup + "remote.origin.fetch +refs/heads/main:refs/remotes/origin/main\nremote.origin.url " + second + "\n"
	if got := remotes(); got != want {
		t.Errorf("remotes = %q, want only the address changed, %q", got, want)
	}

	mustWrite(t, without, "write", story, before+"3\n")
	if got := remotes(); got != want {
		t.Errorf("remotes = %q, want them left alone, %q", got, want)
	}
}

func TestReadingBeforeThereIsARepositoryCreatesNothing(t *testing.T) {
	store, root := newStore(t)

	err := store.Read(func(tree fs.FS) error {
		_, err := fs.ReadDir(tree, ".")
		return err
	})

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read() error = %v, want that there is no folder", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the repository: %v, want none", err)
	}
}
