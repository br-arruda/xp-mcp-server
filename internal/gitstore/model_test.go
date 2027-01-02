package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func writeUsing(store gitstore.Store, model records.ModelMark, message, path, content string) error {
	return store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, path)
		return gitstore.Change{Message: message, Files: []records.File{{Path: path, Content: []byte(content)}}, Model: model}, nil
	}, noAnswer)
}

func mustWriteUsing(t *testing.T, store gitstore.Store, model records.ModelMark, message, path, content string) {
	t.Helper()
	if err := writeUsing(store, model, message, path, content); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
}

func commitModelByHand(t *testing.T, root, content string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), content)
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
}

func chmod(t *testing.T, file string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(file, mode); err != nil {
		t.Fatal(err)
	}
}

func checkModel(t *testing.T, root, want string) {
	t.Helper()
	checkContent(t, root, "../"+records.ModelFile, want)
}

func checkNewer(t *testing.T, err error, says ...string) {
	t.Helper()
	if _, isNewer := errors.AsType[records.OtherModel](err); !isNewer {
		t.Fatalf("error = %v, want the records of a later model", err)
	}
	for _, part := range says {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("the refusal is %q, want %q in it", err, part)
		}
	}
}

func TestAWriteThatUsesALaterModelRaisesTheRecordsToItInTheSameCommit(t *testing.T) {
	store, root := sampleOf(t, 0)

	mustWriteUsing(t, store, records.ModelMark{Version: 6, Release: "0.9.0"}, "tags", story, before+"tags\n")

	checkCommits(t, root, "tags M "+story+" A "+records.ModelFile)
	checkModel(t, root, "6\nxp 0.9.0\n")
	checkStatus(t, root, "")

	for _, model := range []records.ModelMark{{Version: 5}, {Version: 6, Release: "0.9.1"}, {}} {
		mustWriteUsing(t, store, model, "more", story, before+"more "+model.Release+"\n")
		checkCommits(t, root, "more M "+story)
	}
	checkModel(t, root, "6\nxp 0.9.0\n")
}

func TestAWriteThatChangesNoRecordRaisesNoModel(t *testing.T) {
	store, root := sampleOf(t, 0)
	was := commits(t, root)

	mustWriteUsing(t, store, records.ModelMark{Version: 6}, "nothing", story, before)

	if now := commits(t, root); len(now) != len(was) {
		t.Errorf("commits = %v, want none more", now)
	}
	checkStatus(t, root, "")
}

func TestTheModelTakenAwayByHandIsNotWrittenOver(t *testing.T) {
	store, root := sampleOf(t, 6)
	if err := os.Remove(filepath.Join(root, records.ModelFile)); err != nil {
		t.Fatal(err)
	}

	err := writeUsing(store, records.ModelMark{Version: 6}, "tags", story, before+"tags\n")

	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, records.ModelFile)) {
		t.Errorf("Write() error = %v, want the file of the model named", err)
	}
	checkContent(t, root, story, before)
}

func TestRecordsOfALaterModelAreReadAndNothingIsWritten(t *testing.T) {
	store, root := sampleOf(t, 0)
	commitModelByHand(t, root, "7\nxp 0.10.0\n")
	byHand(t, root, story, before+"by hand\n")
	gittest.Git(t, root, "clean", "--quiet", "-fx", "--", hooksFile, markdownFile)
	was, inFolder := commits(t, root), gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all", "--ignored")

	written := write(store, "more", "sample/stories/S002.md", before)
	_, prepared := store.Prepare()

	for _, err := range []error{written, prepared} {
		checkNewer(t, err, "the records in "+root+" are of model 7", "writes only up to model 6", "install xp 0.10.0 or a later release")
	}
	if now := commits(t, root); len(now) != len(was) {
		t.Errorf("commits = %v, want none more", now)
	}
	if now := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all", "--ignored"); now != inFolder {
		t.Errorf("git status = %q, want the folder as it was, %q", now, inFolder)
	}
	if err := store.Read(func(tree fs.FS) error { _, err := fs.ReadFile(tree, story); return err }); err != nil {
		t.Errorf("Read() error = %v", err)
	}
	model, err := store.Model()
	if err != nil || model != (records.ModelMark{Version: 7, Release: "0.10.0"}) {
		t.Errorf("Model() = %+v, %v, want version 5 of 0.10.0", model, err)
	}
}

const ofBefore = "are of model 5, which this xp does not read, so it changes nothing; before this version is used, " +
	"they pass to model 6 by the scripts of the release v0.27.0 of xp, in https://github.com/br-arruda/xp-mcp-server/tree/v0.27.0/scripts, as https://github.com/br-arruda/xp-mcp-server/blob/v0.27.0/README.md#records-of-before says"

func TestRecordsOfAModelOfBeforeAreNeitherReadNorWritten(t *testing.T) {
	store, root := sampleOf(t, 0)
	commitModelByHand(t, root, "5\nxp 0.23.0\n")
	byHand(t, root, story, before+"by hand\n")
	was, inFolder := commits(t, root), gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all", "--ignored")

	written := write(store, "more", "sample/stories/S002.md", before)
	_, prepared := store.Prepare()

	read := store.Read(func(fs.FS) error { return nil })

	for _, err := range []error{written, prepared, read} {
		if err == nil || err.Error() != "the records in "+root+" "+ofBefore {
			t.Errorf("error = %v, want the script that takes them to model 6", err)
		}
	}
	if now := commits(t, root); len(now) != len(was) {
		t.Errorf("commits = %v, want none more", now)
	}
	if now := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all", "--ignored"); now != inFolder {
		t.Errorf("git status = %q, want the folder as it was, %q", now, inFolder)
	}
}

func TestRecordsOfAModelOfBeforeOnTheRemoteAreNotJoinedWithWhatWaitsHere(t *testing.T) {
	here, there, remote := twoHostsOf(t, 0)
	mustWriteUsing(t, here.Store, records.ModelMark{Version: 6}, "here", "sample/stories/S002.md", titled("here"))
	gitstore.ModelsUpTo(t, 5)
	mustWriteUsing(t, there.Store, records.ModelMark{Version: 5}, "there", story, titled("there"))
	there.mustExchange(t)
	gitstore.ModelsUpTo(t, 6)
	was := gittest.Git(t, remote, "rev-parse", "main")

	out := here.Exchange()

	checkSays(t, out, 1, ofBefore)
	checkContent(t, here.root, story, before)
	if gittest.Git(t, remote, "rev-parse", "main") != was {
		t.Error("something was sent")
	}
	if err := write(here.Store, "more", story, titled("more")); err == nil || !strings.Contains(err.Error(), ofBefore) {
		t.Errorf("Write() error = %v, want the records of the remote refused", err)
	}
}

func TestRecordsThatPassedToThisModelAreWrittenAndSentToARemoteThatHasOnlyTheOnesOfBefore(t *testing.T) {
	gitstore.ModelsUpTo(t, 5)
	here, _, remote := twoHostsOf(t, 5)
	gitstore.ModelsUpTo(t, 6)
	commitModelByHand(t, here.root, "6\n")

	mustWriteUsing(t, here.Store, records.ModelMark{Version: 6}, "after", story, titled("after"))
	here.mustExchange(t)

	if sent := gittest.Git(t, remote, "show", "main:"+records.ModelFile); sent != "6\n" {
		t.Errorf("the remote has the model %q, want 6", sent)
	}
}

func TestAModelRaisedByADevelopmentBuildAsksForALaterRelease(t *testing.T) {
	store, root := sampleOf(t, 0)
	commitModelByHand(t, root, "7\n")

	checkNewer(t, write(store, "more", story, before+"more\n"), "install a later release of xp, which writes model 7")
}

func TestAFileOfTheModelThatCannotBeReadHoldsBackEveryWrite(t *testing.T) {
	store, root := sampleOf(t, 0)
	commitModelByHand(t, root, "two\n")

	err := write(store, "more", story, before+"more\n")

	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, records.ModelFile)+": it has to have a number") {
		t.Errorf("Write() error = %v, want what to correct in the file of the model", err)
	}
	if _, err := store.Model(); err == nil {
		t.Error("Model() error = nil, want what to correct")
	}
}

func TestWithoutItsFileTheRecordsAreOfNoModel(t *testing.T) {
	store, _ := sampleOf(t, 0)

	if model, err := store.Model(); err != nil || model != (records.ModelMark{}) {
		t.Errorf("Model() = %+v, %v, want none", model, err)
	}
}

func TestTheModelRaisedHereDoesNotTakeTheAcceptedHooksForOthers(t *testing.T) {
	store, _, _ := withHooks(t)

	mustWriteUsing(t, store, records.ModelMark{Version: 6, Release: "0.9.0"}, "tags", story, before+"tags\n")
	mustWrite(t, store, "more", story, before+"more\n")

	if shown, err := store.ShowHooks(); err != nil || shown.Changes != "" {
		t.Errorf("ShowHooks() = %+v, %v, want nothing changed", shown, err)
	}
}

func TestAFileOfTheModelThatXPWouldNotWriteIsAFileOfTheHooks(t *testing.T) {
	// What is not a model, as xp writes it, may be a program that a hook runs.
	changes := map[string]func(t *testing.T, root string){
		"not a model":      func(t *testing.T, root string) { commitModelByHand(t, root, "run()\n") },
		"no release after": func(t *testing.T, root string) { commitModelByHand(t, root, "6\nxp x; touch pwned\n") },
		"a program": func(t *testing.T, root string) {
			gittest.Git(t, root, "update-index", "--chmod=+x", records.ModelFile)
			chmod(t, filepath.Join(root, records.ModelFile), 0o755)
		},
		"a program by hand": func(t *testing.T, root string) { chmod(t, filepath.Join(root, records.ModelFile), 0o755) },
		"a program in git alone": func(t *testing.T, root string) {
			gittest.Git(t, root, "update-index", "--chmod=+x", records.ModelFile)
		},
	}
	if system.Windows() {
		// Windows keeps in the folder no mode that makes a program of a file.
		delete(changes, "a program by hand")
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			mustWriteUsing(t, store, records.ModelMark{Version: 6, Release: "0.9.0"}, "tags", story, before+"tags\n")

			change(t, root)

			if shown, err := store.ShowHooks(); err != nil || !strings.Contains(shown.Changes, records.ModelFile+", new:") {
				t.Errorf("ShowHooks() = %+v, %v, want the file of the model shown", shown, err)
			}
		})
	}
}

func TestTheRecordsOfALaterModelOnTheRemoteAreBroughtAndNothingElse(t *testing.T) {
	here, there, remote := twoHostsOf(t, 0)
	gitstore.ModelsUpTo(t, 7)
	mustWriteUsing(t, there.Store, records.ModelMark{Version: 7, Release: "0.10.0"}, "later", story, titled("later"))
	there.mustExchange(t)
	gitstore.ModelsUpTo(t, 6)

	here.mustExchange(t)

	checkContent(t, here.root, story, titled("later"))
	checkModel(t, here.root, "7\nxp 0.10.0\n")
	checkNewer(t, write(here.Store, "more", "sample/stories/S002.md", titled("more")), "model 7")
	if out := here.mustExchange(t); out.Sent != 0 {
		t.Errorf("Exchange() = %+v, want nothing sent", out)
	}
	_ = remote
}

func TestWhatWaitsHereIsNotJoinedWithRecordsOfALaterModel(t *testing.T) {
	here, there, remote := twoHostsOf(t, 0)
	mustWrite(t, here.Store, "here", "sample/stories/S002.md", titled("here"))
	gitstore.ModelsUpTo(t, 7)
	mustWriteUsing(t, there.Store, records.ModelMark{Version: 7, Release: "0.10.0"}, "later", story, titled("later"))
	there.mustExchange(t)
	gitstore.ModelsUpTo(t, 6)
	was := gittest.Git(t, remote, "rev-parse", "main")

	out := here.Exchange()

	checkSays(t, out, 1, "are of model 7", "install xp 0.10.0 or a later release")
	checkContent(t, here.root, story, before)
	if gittest.Git(t, remote, "rev-parse", "main") != was {
		t.Error("something was sent")
	}
	checkNewer(t, write(here.Store, "more", "sample/stories/S002.md", titled("more")), "model 7")
}

func TestTheJoinOfTwoHostsThatRaisedTheModelKeepsOneRelease(t *testing.T) {
	here, there, _ := twoHostsOf(t, 0)
	mustWriteUsing(t, there.Store, records.ModelMark{Version: 6, Release: "0.9.0"}, "there", story, titled("there"))
	there.mustExchange(t)
	mustWriteUsing(t, here.Store, records.ModelMark{Version: 6, Release: "0.9.1"}, "here", "sample/stories/S002.md", titled("here"))

	here.mustExchange(t)
	there.mustExchange(t)

	checkSame(t, here, there)
	checkModel(t, here.root, "6\nxp 0.9.1\n")
}

const insane = "---\nstatus: pending\niteration: 1\npriority: insane\n---\n# a\n\n## Acceptance criteria\n\na\n"

func TestAChangeByHandRaisesTheRecordsToItInItsCommit(t *testing.T) {
	store, root := sampleOf(t, 0)
	byHand(t, root, story, insane)

	mustWrite(t, store.OfRelease("0.17.0"), "another", "sample/stories/S002.md", before)

	checkCommits(t, root, "another A sample/stories/S002.md", "sample it01: S001 changed by hand M "+story+" A "+records.ModelFile)
	checkModel(t, root, "6\nxp 0.17.0\n")
	checkStatus(t, root, "")
}

func TestAChangeByHandIsSentWithTheModel(t *testing.T) {
	here, there, _ := twoHostsOf(t, 0)
	byHand(t, here.root, story, insane)

	here.mustExchange(t)
	there.mustExchange(t)

	checkModel(t, there.root, "6\n")
	checkContent(t, there.root, story, insane)
}

func TestAModelWrittenByHandIsCommittedWithTheRecordThatNeedsIt(t *testing.T) {
	for name, write := range map[string]func(t *testing.T, here host){
		"changed by hand, before a write": func(t *testing.T, here host) {
			byHand(t, here.root, story, insane)
			mustWrite(t, here.Store, "another", "sample/stories/S002.md", before)
		},
		"changed by hand, before an exchange": func(t *testing.T, here host) {
			byHand(t, here.root, story, insane)
			here.mustExchange(t)
		},
		"written by xp": func(t *testing.T, here host) {
			mustWriteUsing(t, here.Store, records.ModelMark{Version: 6}, "insane", story, insane)
		},
	} {
		t.Run(name, func(t *testing.T) {
			here, _, _ := twoHostsOf(t, 0)
			gittest.WriteFile(t, filepath.Join(here.root, records.ModelFile), "6\n")

			write(t, here)

			if got := gittest.Git(t, here.root, "log", "-1", "--format=", "--name-only", "--", records.ModelFile); got != records.ModelFile+"\n" {
				t.Errorf("the commit of the model has %q", got)
			}
			commit := strings.TrimSpace(gittest.Git(t, here.root, "log", "-1", "--format=%H", "--", records.ModelFile))
			if got := gittest.Git(t, here.root, "show", "--name-only", "--format=", commit); !strings.Contains(got, story) {
				t.Errorf("the commit of the model has %q, want the record that needs it too", got)
			}
			checkModel(t, here.root, "6\n")
			checkStatus(t, here.root, "")
		})
	}
}

func TestAModelWrittenByHandThatNoRecordNeedsStaysAsItIs(t *testing.T) {
	store, root := sampleOf(t, 0)
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "6\n")

	mustWrite(t, store, "change", story, titled("changed"))

	checkCommits(t, root, "change M "+story)
	checkStatus(t, root, "?? "+records.ModelFile+"\n")
}

func TestTheModelIsNotLeftRaisedWhenTheChangeByHandCannotBeCommitted(t *testing.T) {
	store, root := sampleOf(t, 0)
	byHand(t, root, story, insane)
	gittest.BeforeGit(t, "commit --quiet", standin.Fail("it failed\n", 1))

	err := write(store, "another", "sample/stories/S002.md", before)

	if err == nil || !strings.Contains(err.Error(), "it failed") {
		t.Errorf("Write() error = %v, want what git said", err)
	}
	if _, err := os.Stat(filepath.Join(root, records.ModelFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file of the model: %v, want none", err)
	}
	checkContent(t, root, story, insane)
}

func TestTheModelIsRaisedInTheCommitThatNeedsItAlsoWithTheHooks(t *testing.T) {
	const byHandWithRelease = "6\nxp 0.99.0\n"
	later := records.ModelMark{Version: 6, Release: "0.17.0"}
	other := func(t *testing.T, store gitstore.Store) { mustWrite(t, store, "other", secondStory, before) }
	insaneByXP := func(t *testing.T, store gitstore.Store) {
		mustWriteUsing(t, store, later, "insane", story, insane)
	}
	for name, test := range map[string]struct {
		byHand map[string]string
		write  func(t *testing.T, store gitstore.Store)
		model  string
		// Which commit raises it, of all that has the file of the model.
		commit string
	}{
		"by what xp writes": {nil, insaneByXP, "6\nxp 0.17.0\n", "insane M " + story + " A " + records.ModelFile},
		"by what was changed by hand": {
			map[string]string{story: insane}, other, "6\nxp 0.17.0\n", "sample it01: S001 changed by hand M " + story + " A " + records.ModelFile,
		},
		"written by hand, for what xp writes": {
			map[string]string{"../" + records.ModelFile: byHandWithRelease}, insaneByXP, byHandWithRelease, "insane M " + story + " A " + records.ModelFile,
		},
		"written by hand, for what was changed by hand": {
			map[string]string{story: insane, "../" + records.ModelFile: byHandWithRelease}, other, byHandWithRelease,
			"sample it01: S001 changed by hand M " + story + " A " + records.ModelFile,
		},
		"by a new project": {nil, func(t *testing.T, store gitstore.Store) {
			err := store.Create("third", func(fs.FS) (gitstore.Change, error) {
				files := []records.File{{Path: "third/project.md", Content: []byte("---\nworktrees: none\n---\n")}}
				return gitstore.Change{Message: "third: created", Files: files, Model: later}, nil
			}, noAnswer)
			if err != nil {
				t.Fatal(err)
			}
		}, "6\nxp 0.17.0\n", "third: created A third/project.md A " + records.ModelFile},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.HereAndOnWindows(t, func(t *testing.T) {
				store, root, _ := withHooksOf(t, 0)
				for file, content := range test.byHand {
					byHand(t, root, file, content)
				}

				test.write(t, store.OfRelease("0.17.0"))

				if got := commitsOfTheModel(t, root); len(got) != 1 || got[0] != test.commit {
					t.Errorf("the commits with the model are %q, want %q", got, test.commit)
				}
				checkModel(t, root, test.model)
				if got := gittest.Git(t, root, "show", "HEAD:"+records.ModelFile); got != test.model {
					t.Errorf("git has the model %q, want %q", got, test.model)
				}
				checkStatus(t, root, "")
				mustWrite(t, store, "the next one", "sample/stories/S003.md", before)
			})
		})
	}
}

func commitsOfTheModel(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	for _, commit := range commits(t, root) {
		if strings.Contains(commit, records.ModelFile) {
			found = append(found, commit)
		}
	}
	return found
}

func TestTwoProjectsThatRaiseTheModelAtTheSameTimeRaiseItOnce(t *testing.T) {
	store, root, preCommit := twoProjectsOf(t, 0)
	later := records.ModelMark{Version: 6, Release: "0.17.0"}
	var ofOther error
	var isSecond atomic.Bool
	gittest.DuringTheHooks(t, preCommit, func(*standin.Call) {
		if isSecond.Swap(true) {
			return
		}
		ofOther = store.Write("other", func(tree fs.FS) (gitstore.Change, error) {
			_, err := fs.ReadFile(tree, storyOfOther)
			return gitstore.Change{Message: "other", Files: []records.File{{Path: storyOfOther, Content: []byte(insane)}}, Model: later}, err
		}, noAnswer)
	})

	err := writeUsing(store, later, "sample", story, insane)

	if err := errors.Join(err, ofOther); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkCommits(t, root, "sample M "+story, "other M "+storyOfOther+" A "+records.ModelFile)
	checkModel(t, root, "6\nxp 0.17.0\n")
	checkStatus(t, root, "")
	if err := store.RefuseOtherHooks(); err != nil {
		t.Errorf("RefuseOtherHooks() = %v, want the hooks still accepted", err)
	}
}

const withNoMark = "are of model 1, which this xp does not read, so it changes nothing; before this version is used, " +
	"they pass to model 6 by the scripts of the release v0.27.0 of xp, in https://github.com/br-arruda/xp-mcp-server/tree/v0.27.0/scripts, as https://github.com/br-arruda/xp-mcp-server/blob/v0.27.0/README.md#records-of-before says"

// recordsWithNoMark commits records in the form of before, as the releases that wrote no file of the model left them.
func recordsWithNoMark(t *testing.T, root string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(root, "acme/shop/web/project.md"), "---\nrepository: git@example.com:acme/shop.git\n---\n")
	gittest.WriteFile(t, filepath.Join(root, "acme/shop/web/it01/S001.md"), before)
	gittest.Git(t, root, "add", "--all")
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "of before")
}

func TestRecordsWithNoMarkInTheFormOfBeforeAreNeitherReadNorWritten(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	root := filepath.Join(t.TempDir(), "records")
	gittest.Git(t, "", "init", "--quiet", "--initial-branch=main", root)
	recordsWithNoMark(t, root)
	store := gitstore.New(root, "projects", "")

	written := write(store, "create", story, before)
	_, prepared := store.Prepare()
	read := store.Read(func(fs.FS) error { return nil })

	for _, err := range []error{written, prepared, read} {
		if err == nil || err.Error() != "the records in "+root+" "+withNoMark {
			t.Errorf("error = %v, want the script that takes them to model 6", err)
		}
	}
	if now := commits(t, root); len(now) != 1 {
		t.Errorf("commits = %v, want none more", now)
	}
	checkStatus(t, root, "")
}

func TestRecordsWithNoMarkInTheFormOfBeforeOnTheRemoteAreNotWrittenOver(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	for _, isFetched := range []bool{true, false} {
		folder := t.TempDir()
		remote, old, root := filepath.Join(folder, "remote"), filepath.Join(folder, "old"), filepath.Join(folder, "records")
		gittest.Git(t, "", "init", "--quiet", "--bare", "--initial-branch=main", remote)
		gittest.Git(t, "", "init", "--quiet", "--initial-branch=main", old)
		recordsWithNoMark(t, old)
		gittest.Git(t, old, "push", "--quiet", remote, "main")
		was := gittest.Git(t, remote, "rev-parse", "main")
		gittest.Git(t, "", "init", "--quiet", "--initial-branch=main", root)
		gittest.Git(t, root, "remote", "add", "origin", remote)
		if isFetched {
			gittest.Git(t, root, "fetch", "--quiet", "origin")
		}
		store := gitstore.New(root, "projects", remote)

		err := write(store, "create", story, before)
		out := store.Sync()

		if isFetched && (err == nil || !strings.Contains(err.Error(), withNoMark)) {
			t.Errorf("Write() error = %v, want the records of the remote refused", err)
		}
		if !isFetched && !strings.Contains(out.Reason, withNoMark) {
			t.Errorf("Sync() = %+v, want the records of the remote refused", out)
		}
		if err := write(store, "more", "sample/stories/S002.md", before); err == nil || !strings.Contains(err.Error(), withNoMark) {
			t.Errorf("Write() error = %v after the sync, want the records of before refused", err)
		}
		if gittest.Git(t, remote, "rev-parse", "main") != was {
			t.Error("something was sent")
		}
	}
}

func TestNewRecordsWithNoMarkYetAreWritten(t *testing.T) {
	store, root := sampleOf(t, 0)
	// The code of a spike may have a file of any name.
	byHand(t, root, "sample/spikes/K001/README.md", spikeText)
	byHand(t, root, "sample/spikes/K001/docs/project.md", "of the code\n")

	mustWriteUsing(t, store, records.ModelMark{Version: 6}, "tags", story, before+"tags\n")

	checkModel(t, root, "6\n")
}

func TestAProjectOfBeforeInARepositoryNamedAsAFolderOfThisModelIsNotTakenForCode(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	root := filepath.Join(t.TempDir(), "records")
	gittest.Git(t, "", "init", "--quiet", "--initial-branch=main", root)
	gittest.WriteFile(t, filepath.Join(root, "acme/spikes/K001/project.md"), "---\nrepository: git.example.com/acme/spikes\n---\n")

	err := write(gitstore.New(root, "projects", ""), "create", story, before)

	if err == nil || !strings.Contains(err.Error(), withNoMark) {
		t.Errorf("Write() error = %v, want the records of before refused", err)
	}
}
