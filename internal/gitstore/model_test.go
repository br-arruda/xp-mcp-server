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
	checkContent(t, root, "../../"+records.ModelFile, want)
}

func checkNewer(t *testing.T, err error, says ...string) {
	t.Helper()
	if _, isNewer := errors.AsType[records.Newer](err); !isNewer {
		t.Fatalf("error = %v, want the records of a later model", err)
	}
	for _, part := range says {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("the refusal is %q, want %q in it", err, part)
		}
	}
}

func TestAWriteThatUsesALaterModelRaisesTheRecordsToItInTheSameCommit(t *testing.T) {
	store, root := sample(t)

	mustWriteUsing(t, store, records.ModelMark{Version: 2, Release: "0.9.0"}, "tags", story, before+"tags\n")

	checkCommits(t, root, "tags M "+story+" A "+records.ModelFile)
	checkModel(t, root, "2\nxp 0.9.0\n")
	checkStatus(t, root, "")

	for _, model := range []records.ModelMark{{Version: 1}, {Version: 2, Release: "0.9.1"}, {}} {
		mustWriteUsing(t, store, model, "more", story, before+"more "+model.Release+"\n")
		checkCommits(t, root, "more M "+story)
	}
	checkModel(t, root, "2\nxp 0.9.0\n")
}

func TestAWriteThatChangesNoRecordRaisesNoModel(t *testing.T) {
	store, root := sample(t)
	was := commits(t, root)

	mustWriteUsing(t, store, records.ModelMark{Version: 2}, "nothing", story, before)

	if now := commits(t, root); len(now) != len(was) {
		t.Errorf("commits = %v, want none more", now)
	}
	checkStatus(t, root, "")
}

func TestTheModelChangedByHandIsNotWrittenOver(t *testing.T) {
	store, root := sample(t)
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "1\n")

	err := writeUsing(store, records.ModelMark{Version: 2}, "tags", story, before+"tags\n")

	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, records.ModelFile)) {
		t.Errorf("Write() error = %v, want the file of the model named", err)
	}
	checkModel(t, root, "1\n")
	checkContent(t, root, story, before)
}

func TestRecordsOfALaterModelAreReadAndNothingIsWritten(t *testing.T) {
	store, root := sample(t)
	commitModelByHand(t, root, "4\nxp 0.10.0\n")
	byHand(t, root, story, before+"by hand\n")
	gittest.Git(t, root, "clean", "--quiet", "-fx", "--", hooksFile, markdownFile)
	was, inFolder := commits(t, root), gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all", "--ignored")

	written := write(store, "more", "sample/it01/S002.md", before)
	_, prepared := store.Prepare()

	for _, err := range []error{written, prepared} {
		checkNewer(t, err, "the records in "+root+" are of model 4", "writes only up to model 3", "install xp 0.10.0 or a later release")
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
	if err != nil || model != (records.ModelMark{Version: 4, Release: "0.10.0"}) {
		t.Errorf("Model() = %+v, %v, want version 4 of 0.10.0", model, err)
	}
}

func TestAModelRaisedByADevelopmentBuildAsksForALaterRelease(t *testing.T) {
	store, root := sample(t)
	commitModelByHand(t, root, "4\n")

	checkNewer(t, write(store, "more", story, before+"more\n"), "install a later release of xp, which writes model 4")
}

func TestAFileOfTheModelThatCannotBeReadHoldsBackEveryWrite(t *testing.T) {
	store, root := sample(t)
	commitModelByHand(t, root, "two\n")

	err := write(store, "more", story, before+"more\n")

	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, records.ModelFile)+": it has to have a number") {
		t.Errorf("Write() error = %v, want what to correct in the file of the model", err)
	}
	if _, err := store.Model(); err == nil {
		t.Error("Model() error = nil, want what to correct")
	}
}

func TestWithoutItsFileTheRecordsAreOfTheFirstModel(t *testing.T) {
	store, _ := sample(t)

	if model, err := store.Model(); err != nil || model != records.FirstModel {
		t.Errorf("Model() = %+v, %v, want the first", model, err)
	}
}

func TestTheModelRaisedHereDoesNotTakeTheAcceptedHooksForOthers(t *testing.T) {
	store, _, _ := withHooks(t)

	mustWriteUsing(t, store, records.ModelMark{Version: 2, Release: "0.9.0"}, "tags", story, before+"tags\n")
	mustWrite(t, store, "more", story, before+"more\n")

	if shown, err := store.ShowHooks(); err != nil || shown.Changes != "" {
		t.Errorf("ShowHooks() = %+v, %v, want nothing changed", shown, err)
	}
}

func TestAFileOfTheModelThatXPWouldNotWriteIsAFileOfTheHooks(t *testing.T) {
	// What is not a model, as xp writes it, may be a program that a hook runs.
	changes := map[string]func(t *testing.T, root string){
		"not a model":      func(t *testing.T, root string) { commitModelByHand(t, root, "run()\n") },
		"no release after": func(t *testing.T, root string) { commitModelByHand(t, root, "2\nxp x; touch pwned\n") },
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
			mustWriteUsing(t, store, records.ModelMark{Version: 2, Release: "0.9.0"}, "tags", story, before+"tags\n")

			change(t, root)

			if shown, err := store.ShowHooks(); err != nil || !strings.Contains(shown.Changes, records.ModelFile+", new:") {
				t.Errorf("ShowHooks() = %+v, %v, want the file of the model shown", shown, err)
			}
		})
	}
}

func TestTheRecordsOfALaterModelOnTheRemoteAreBroughtAndNothingElse(t *testing.T) {
	here, there, remote := twoHosts(t)
	gitstore.ModelsUpTo(t, 4)
	mustWriteUsing(t, there.Store, records.ModelMark{Version: 4, Release: "0.10.0"}, "later", story, titled("later"))
	there.mustExchange(t)
	gitstore.ModelsUpTo(t, 3)

	here.mustExchange(t)

	checkContent(t, here.root, story, titled("later"))
	checkModel(t, here.root, "4\nxp 0.10.0\n")
	checkNewer(t, write(here.Store, "more", "sample/it01/S002.md", titled("more")), "model 4")
	if out := here.mustExchange(t); out.Sent != 0 {
		t.Errorf("Exchange() = %+v, want nothing sent", out)
	}
	_ = remote
}

func TestWhatWaitsHereIsNotJoinedWithRecordsOfALaterModel(t *testing.T) {
	here, there, remote := twoHosts(t)
	mustWrite(t, here.Store, "here", "sample/it01/S002.md", titled("here"))
	gitstore.ModelsUpTo(t, 4)
	mustWriteUsing(t, there.Store, records.ModelMark{Version: 4, Release: "0.10.0"}, "later", story, titled("later"))
	there.mustExchange(t)
	gitstore.ModelsUpTo(t, 3)
	was := gittest.Git(t, remote, "rev-parse", "main")

	out := here.Exchange()

	checkSays(t, out, 1, "are of model 4", "install xp 0.10.0 or a later release")
	checkContent(t, here.root, story, before)
	if gittest.Git(t, remote, "rev-parse", "main") != was {
		t.Error("something was sent")
	}
	checkNewer(t, write(here.Store, "more", "sample/it01/S002.md", titled("more")), "model 4")
}

func TestTheJoinOfTwoHostsKeepsTheLaterModel(t *testing.T) {
	gitstore.ModelsUpTo(t, 4)
	for name, models := range map[string][2]records.ModelMark{
		"later there":      {{Version: 2, Release: "0.9.0"}, {Version: 4, Release: "0.10.0"}},
		"later here":       {{Version: 4, Release: "0.10.0"}, {Version: 2, Release: "0.9.0"}},
		"the same, by two": {{Version: 2, Release: "0.9.1"}, {Version: 2, Release: "0.9.0"}},
	} {
		t.Run(name, func(t *testing.T) {
			here, there, _ := twoHosts(t)
			mustWriteUsing(t, there.Store, models[1], "there", story, titled("there"))
			there.mustExchange(t)
			mustWriteUsing(t, here.Store, models[0], "here", "sample/it01/S002.md", titled("here"))

			here.mustExchange(t)
			there.mustExchange(t)

			want := models[0]
			if models[1].Version > want.Version {
				want = models[1]
			}
			checkSame(t, here, there)
			checkModel(t, here.root, string(want.Content()))
		})
	}
}

const insane = "---\ntitle: a\nstatus: pending\npriority: insane\n---\n\n## Acceptance criteria\n\na\n"

func TestAChangeByHandThatUsesALaterModelRaisesTheRecordsToItInItsCommit(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, story, insane)

	mustWrite(t, store.OfRelease("0.17.0"), "another", "sample/it01/S002.md", before)

	checkCommits(t, root, "another A sample/it01/S002.md", "sample it01: S001 changed by hand M "+story+" A "+records.ModelFile)
	checkModel(t, root, "3\nxp 0.17.0\n")
	checkStatus(t, root, "")
}

func TestASettingByHandThatALaterModelBroughtRaisesTheRecordsToIt(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, "sample/project.md", "---\nworktrees: none\n---\n")

	mustWrite(t, store, "another", "sample/it01/S002.md", before)

	checkModel(t, root, "3\n")
}

func TestAThemeThatBecameATagByHandRaisesTheRecordsInItsCommit(t *testing.T) {
	const second = "sample/it02/S001.md"
	themed := strings.Replace(before, "\ntitle: ", "\ntheme: CLI\ntitle: ", 1)
	tagged := strings.Replace(before, "\ntitle: ", "\ntags: [cli]\ntitle: ", 1)
	for name, change := range map[string]func(t *testing.T, root string){
		"where it was": func(t *testing.T, root string) { byHand(t, root, story, tagged) },
		"in another iteration": func(t *testing.T, root string) {
			byHand(t, root, second, tagged)
			if err := os.Remove(filepath.Join(root, "acme/repo", story)); err != nil {
				t.Fatal(err)
			}
		},
		// As a conversion leaves them that was killed before its commit.
		"with the model raised": func(t *testing.T, root string) {
			commitModelByHand(t, root, "2\n")
			byHand(t, root, story, tagged)
			gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "3\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			byHand(t, root, story, themed)
			mustWrite(t, store, "another", "sample/it01/S002.md", before)
			if model, err := store.Model(); err != nil || model != records.FirstModel {
				t.Fatalf("Model() = %+v, %v, want the first with a theme that is still one", model, err)
			}
			change(t, root)

			mustWrite(t, store, "one more", "sample/it01/S003.md", before)

			checkModel(t, root, "3\n")
			checkStatus(t, root, "")
			if got := gittest.Git(t, root, "log", "-1", "--format=%s", "--", records.ModelFile); !strings.HasSuffix(got, " changed by hand\n") {
				t.Errorf("the model was raised by %q, want the commit of the change by hand", got)
			}
		})
	}
}

func TestAChangeByHandThatUsesNothingNewLeavesTheModelAsItIs(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, story, titled("by hand"))
	was := len(commits(t, root))

	mustWrite(t, store, "another", "sample/it01/S002.md", before)

	if now := commits(t, root); len(now) != was+2 || strings.Contains(strings.Join(now, "\n"), records.ModelFile) {
		t.Errorf("commits =\n%s\nwant two more, and none with the model", strings.Join(now, "\n"))
	}
	if model, err := store.Model(); err != nil || model != records.FirstModel {
		t.Errorf("Model() = %+v, %v, want the first", model, err)
	}
}

func TestAChangeByHandThatUsesALaterModelIsSentWithIt(t *testing.T) {
	here, there, _ := twoHosts(t)
	byHand(t, here.root, story, insane)

	here.mustExchange(t)
	there.mustExchange(t)

	checkModel(t, there.root, "3\n")
	checkContent(t, there.root, story, insane)
}

func TestAModelWrittenByHandIsCommittedWithTheRecordThatNeedsIt(t *testing.T) {
	for name, write := range map[string]func(t *testing.T, here host){
		"changed by hand, before a write": func(t *testing.T, here host) {
			byHand(t, here.root, story, insane)
			mustWrite(t, here.Store, "another", "sample/it01/S002.md", before)
		},
		"changed by hand, before an exchange": func(t *testing.T, here host) {
			byHand(t, here.root, story, insane)
			here.mustExchange(t)
		},
		"written by xp": func(t *testing.T, here host) {
			mustWriteUsing(t, here.Store, records.ModelMark{Version: 3}, "insane", story, insane)
		},
	} {
		t.Run(name, func(t *testing.T) {
			here, _, _ := twoHosts(t)
			gittest.WriteFile(t, filepath.Join(here.root, records.ModelFile), "3\n")

			write(t, here)

			if got := gittest.Git(t, here.root, "log", "-1", "--format=", "--name-only", "--", records.ModelFile); got != records.ModelFile+"\n" {
				t.Errorf("the commit of the model has %q", got)
			}
			commit := strings.TrimSpace(gittest.Git(t, here.root, "log", "-1", "--format=%H", "--", records.ModelFile))
			if got := gittest.Git(t, here.root, "show", "--name-only", "--format=", commit); !strings.Contains(got, story) {
				t.Errorf("the commit of the model has %q, want the record that needs it too", got)
			}
			checkModel(t, here.root, "3\n")
			checkStatus(t, here.root, "")
		})
	}
}

func TestAModelWrittenByHandThatNoRecordNeedsStaysAsItIs(t *testing.T) {
	store, root := sample(t)
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "3\n")

	mustWrite(t, store, "change", story, titled("changed"))

	checkCommits(t, root, "change M "+story)
	checkStatus(t, root, "?? "+records.ModelFile+"\n")
}

func TestTheModelIsNotLeftRaisedWhenTheChangeByHandCannotBeCommitted(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, story, insane)
	gittest.BeforeGit(t, "commit --quiet", standin.Fail("it failed\n", 1))

	err := write(store, "another", "sample/it01/S002.md", before)

	if err == nil || !strings.Contains(err.Error(), "it failed") {
		t.Errorf("Write() error = %v, want what git said", err)
	}
	if _, err := os.Stat(filepath.Join(root, records.ModelFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file of the model: %v, want none", err)
	}
	checkContent(t, root, story, insane)
}

func TestTheModelIsRaisedInTheCommitThatNeedsItAlsoWithTheHooks(t *testing.T) {
	const byHandWithRelease = "3\nxp 0.99.0\n"
	later := records.ModelMark{Version: 3, Release: "0.17.0"}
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
		"by what xp writes": {nil, insaneByXP, "3\nxp 0.17.0\n", "insane M " + story + " A " + records.ModelFile},
		"by what was changed by hand": {
			map[string]string{story: insane}, other, "3\nxp 0.17.0\n", "sample it01: S001 changed by hand M " + story + " A " + records.ModelFile,
		},
		"written by hand, for what xp writes": {
			map[string]string{"../../" + records.ModelFile: byHandWithRelease}, insaneByXP, byHandWithRelease, "insane M " + story + " A " + records.ModelFile,
		},
		"written by hand, for what was changed by hand": {
			map[string]string{story: insane, "../../" + records.ModelFile: byHandWithRelease}, other, byHandWithRelease,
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
		}, "3\nxp 0.17.0\n", "third: created A third/project.md A " + records.ModelFile},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.HereAndOnWindows(t, func(t *testing.T) {
				store, root, _ := withHooks(t)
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
				mustWrite(t, store, "the next one", "sample/it01/S003.md", before)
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
	store, root, preCommit := twoProjects(t)
	later := records.ModelMark{Version: 3, Release: "0.17.0"}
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
	checkModel(t, root, "3\nxp 0.17.0\n")
	checkStatus(t, root, "")
	if err := store.RefuseOtherHooks(); err != nil {
		t.Errorf("RefuseOtherHooks() = %v, want the hooks still accepted", err)
	}
}
