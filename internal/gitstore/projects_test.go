package gitstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const (
	storyOfOther = "other/stories/S001.md"
	secondStory  = "sample/stories/S002.md"
)

func writeIn(store gitstore.Store, project, message, path, content string) error {
	return store.Write(project, func(tree fs.FS) (gitstore.Change, error) {
		_, _ = fs.ReadFile(tree, path)
		return gitstore.Change{Message: message, Files: []records.File{{Path: path, Content: []byte(content)}}}, nil
	}, noAnswer)
}

// twoProjects are sample and another project with a story of its own, with the hooks accepted.
func twoProjects(t *testing.T) (store gitstore.Store, root, preCommit string) {
	t.Helper()
	return twoProjectsOf(t, records.LastModel)
}

func twoProjectsOf(t *testing.T, model int) (store gitstore.Store, root, preCommit string) {
	t.Helper()
	store, root, preCommit = withHooksOf(t, model)
	withoutHooks := store.WithHooks(false)
	for path, content := range map[string]string{
		"other/project.md": "---\n---\n", "other/iterations/01.md": "---\nstatus: open\n---\n# a\n", storyOfOther: before,
	} {
		if err := writeIn(withoutHooks, "other", "create "+path, path, content); err != nil {
			t.Fatal(err)
		}
	}
	return store, root, preCommit
}

// inTheFirstHooks does the play once, while the hooks run for the first time.
func inTheFirstHooks(t *testing.T, preCommit string, play func(call *standin.Call)) {
	t.Helper()
	var once sync.Once
	gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) { once.Do(func() { play(call) }) })
}

// appendTo answers a plan that adds the line to the story as it is, and counts how many times it was asked.
func appendTo(file, line string, asked *atomic.Int32) func(fs.FS) (gitstore.Change, error) {
	return func(tree fs.FS) (gitstore.Change, error) {
		asked.Add(1)
		content, err := fs.ReadFile(tree, file)
		return gitstore.Change{Message: line, Files: []records.File{{Path: file, Content: append(content, line+"\n"...)}}}, err
	}
}

func checkNoCheckIsLeft(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "xp-check") {
			t.Errorf("%s is still there", entry.Name())
		}
	}
}

func TestTheHooksOfTwoProjectsRunAtTheSameTime(t *testing.T) {
	for name, changedByHand := range map[string]bool{"for the write": false, "for what was changed by hand": true} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := twoProjects(t)
			if changedByHand {
				byHand(t, root, story, before+"by hand\n")
				byHand(t, root, storyOfOther, before+"by hand\n")
			}
			var running atomic.Int32
			var together atomic.Bool
			gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) {
				running.Add(1)
				defer running.Add(-1)
				for deadline := time.Now().Add(20 * time.Second); !together.Load() && time.Now().Before(deadline) && call.Sleep(5*time.Millisecond); {
					together.CompareAndSwap(false, running.Load() == 2)
				}
			})

			failed := make(chan error)
			go func() { failed <- writeIn(store, "sample", "one", secondStory, before) }()
			go func() { failed <- writeIn(store, "other", "two", "other/stories/S002.md", before) }()

			if err := errors.Join(<-failed, <-failed); err != nil {
				t.Errorf("Write() error = %v", err)
			}
			if !together.Load() {
				t.Error("the hooks of one project waited for those of the other")
			}
			checkStatus(t, root, "")
			checkNoCheckIsLeft(t, root)
		})
	}
}

func TestInTheSameProjectAWriteWaitsForTheWholeOfTheOneBeforeItAndIsToldOfIt(t *testing.T) {
	store, root, preCommit := twoProjects(t)
	gitstore.WaitForALockOnly(t, 50*time.Millisecond)
	var asked atomic.Int32
	var refused, ofOther error
	inTheFirstHooks(t, preCommit, func(*standin.Call) {
		refused = store.Write("sample", appendTo(secondStory, "never", &asked), noAnswer)
		ofOther = writeIn(store.WithHooks(false), "other", "meanwhile", storyOfOther, before+"meanwhile\n")
	})

	err := store.Doing("xp edit").Write("sample", appendTo(story, "first", &atomic.Int32{}), noAnswer)

	checkRefusal(t, refused, fmt.Sprintf("process %d (xp edit in acme/repo/sample) has held the lock of the project acme/repo/sample in %s since ", os.Getpid(), root))
	if asked.Load() != 0 {
		t.Error("the write that waited looked at the records before the one before it ended")
	}
	if err != nil || ofOther != nil {
		t.Errorf("the write that had the project: %v, and the one of another project: %v, want both done", err, ofOther)
	}
	checkCommits(t, root, "first M "+story, "meanwhile M "+storyOfOther)
	mustWrite(t, store, "after", secondStory, before)
}

func TestTheTimeThatAWriteWaitsCountsTheTwoLocksTogether(t *testing.T) {
	store, root := sample(t)
	of, err := filepath.Glob(filepath.Join(root, ".git", "xp-lock-*"))
	if err != nil || len(of) != 1 {
		t.Fatalf("the locks of the projects are %v (%v), want one", of, err)
	}
	const limit = 4 * time.Second
	gitstore.WaitForALockOnly(t, limit)
	here := host{store, root}
	defer hold(t, here, "xp-lock")()
	holdFor(t, here, filepath.Base(of[0]), limit*3/4)
	began := time.Now()

	err = write(store, "change", story, titled("changed"))

	checkRefusal(t, err, "after a wait of "+limit.String())
	if took := time.Since(began); took < limit || took > limit*3/2 {
		t.Errorf("the write waited for %v, want about the %v that it has for all of its waits", took, limit)
	}
}

// byAnEarlierXP writes as every xp did before the projects had locks of their own: all of it under the lock of the records,
// after it took away what a killed xp was checking.
func byAnEarlierXP(t *testing.T, root, file, content string) {
	t.Helper()
	held, err := os.OpenFile(filepath.Join(root, ".git", "xp-lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Error(err)
		return
	}
	defer func() { _ = held.Close() }()
	for deadline := time.Now().Add(10 * time.Second); lock.Try(held, lock.Alone) != nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Error("the lock of the records is held while the hooks run")
			return
		}
	}
	path := filepath.Join(root, "acme/repo", file)
	if err := errors.Join(os.RemoveAll(filepath.Join(root, ".git", "xp-check")), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Error(err)
		return
	}
	gittest.Git(t, root, "add", "--force", path)
	gittest.Git(t, root, "-c", "user.name=xp", "-c", "user.email=xp@localhost", "commit", "--quiet", "--only", "--message", "by an earlier xp", path)
}

func TestWhatChangesWhileTheHooksRunIsNeitherLostNorWrittenOver(t *testing.T) {
	const line = "by this xp"
	for name, test := range map[string]struct {
		meanwhile func(t *testing.T, store gitstore.Store, root string)
		asked     int32
		// What the story and the record that the change creates by the first number that is free have at the end.
		story, created string
		commits        []string
	}{
		"a person changes the same record": {
			func(t *testing.T, _ gitstore.Store, root string) { byHand(t, root, story, before+"by hand  \n") }, 2,
			before + "by hand\n" + line + "\n", secondStory,
			[]string{line + " M " + story + " A " + secondStory, "sample it01: S001 changed by hand M " + story},
		},
		"an earlier xp changes the same record": {
			func(t *testing.T, _ gitstore.Store, root string) { byAnEarlierXP(t, root, story, before+"earlier\n") }, 2,
			before + "earlier\n" + line + "\n", secondStory,
			[]string{line + " M " + story + " A " + secondStory, "by an earlier xp M " + story},
		},
		"an earlier xp takes the number": {
			func(t *testing.T, _ gitstore.Store, root string) { byAnEarlierXP(t, root, secondStory, before) }, 2,
			before + line + "\n", "sample/stories/S003.md",
			[]string{line + " M " + story + " A sample/stories/S003.md", "by an earlier xp A " + secondStory},
		},
		"a person takes the number": {
			func(t *testing.T, _ gitstore.Store, root string) { byHand(t, root, secondStory, before) }, 2,
			before + line + "\n", "sample/stories/S003.md",
			[]string{line + " M " + story + " A sample/stories/S003.md", "sample it01: S002 changed by hand A " + secondStory},
		},
		"this xp writes in another project": {
			func(t *testing.T, store gitstore.Store, _ string) {
				if err := writeIn(store.WithHooks(false), "other", "other", storyOfOther, before+"other\n"); err != nil {
					t.Error(err)
				}
			}, 1,
			before + line + "\n", secondStory,
			[]string{line + " M " + story + " A " + secondStory, "other M " + storyOfOther},
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := twoProjects(t)
			gitstore.WaitForALockOnly(t, 10*time.Second)
			inTheFirstHooks(t, preCommit, func(*standin.Call) { test.meanwhile(t, store, root) })
			var asked atomic.Int32

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				change, err := appendTo(story, line+"  ", &asked)(tree)
				change.Message = line
				if err != nil {
					return change, err
				}
				entries, err := fs.ReadDir(tree, "sample/stories")
				created := fmt.Sprintf("sample/stories/S%03d.md", len(entries)+1)
				change.Files = append(change.Files, records.File{Path: created, Content: []byte(before)})
				return change, err
			}, noAnswer)

			if err != nil {
				t.Fatalf("Write() error = %v", err)
			}
			if asked.Load() != test.asked {
				t.Errorf("the change was made %d times, want %d", asked.Load(), test.asked)
			}
			// The hooks correct the end of the line, also of what was changed by hand.
			checkContent(t, root, story, test.story)
			checkContent(t, root, test.created, before)
			checkCommits(t, root, test.commits...)
			checkStatus(t, root, "")
			checkNoCheckIsLeft(t, root)
		})
	}
}

func TestAWriteIsDoneWhileAPersonSavesAnotherRecordOfTheProjectDuringEveryRunOfTheHooks(t *testing.T) {
	store, root, preCommit := twoProjects(t)
	mustWrite(t, store.WithHooks(false), "create", secondStory, before)
	gitstore.HooksTakeOnly(t, 5000)
	var saves, asked atomic.Int32
	gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) {
		byHand(t, root, secondStory, fmt.Sprintf("%ssaved %d\n", before, saves.Add(1)))
		call.Sleep(time.Second)
	})

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, err := fs.ReadFile(tree, secondStory)
		// As with the time of a change, no two are the same.
		change, failed := appendTo(story, fmt.Sprintf("change %d", asked.Load()+1), &asked)(tree)
		return change, errors.Join(err, failed)
	}, noAnswer)

	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	checkContent(t, root, story, fmt.Sprintf("%schange %d\n", before, asked.Load()))
	checkContent(t, root, secondStory, fmt.Sprintf("%ssaved %d\n", before, saves.Load()))
	checkNoCheckIsLeft(t, root)
	gittest.DuringTheHooks(t, preCommit, func(*standin.Call) {})
	mustWrite(t, store, "the next one", "sample/stories/S003.md", before)
	checkStatus(t, root, "")
}

func TestAChangeThatCanNoLongerBeMadeAfterTheHooksIsRefused(t *testing.T) {
	const iteration = "sample/iterations/01.md"
	for name, test := range map[string]struct {
		file string
		// Whether the change can still be made.
		isOpen func(tree fs.FS) bool
	}{
		"for the record that it writes": {story, func(tree fs.FS) bool {
			content, _ := fs.ReadFile(tree, story)
			return string(content) == before
		}},
		"for one that it only reads": {iteration, func(tree fs.FS) bool {
			content, _ := fs.ReadFile(tree, iteration)
			return string(content) != titled("done")
		}},
		"for one that it finds in a folder": {secondStory, func(tree fs.FS) bool {
			entries, _ := fs.ReadDir(tree, "sample/stories")
			return !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == "S002.md" })
		}},
		"for one that was not there": {secondStory, func(tree fs.FS) bool {
			_, err := fs.Stat(tree, secondStory)
			return errors.Is(err, fs.ErrNotExist)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := twoProjects(t)
			gitstore.WaitForALockOnly(t, 10*time.Second)
			inTheFirstHooks(t, preCommit, func(*standin.Call) { byAnEarlierXP(t, root, test.file, titled("done")) })
			refusal := errors.New("it is done")

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				if _, err := fs.ReadFile(tree, story); err != nil || !test.isOpen(tree) {
					return gitstore.Change{}, errors.Join(refusal, err)
				}
				return gitstore.Change{Message: "late", Files: []records.File{{Path: story, Content: []byte(titled("late"))}}}, nil
			}, noAnswer)

			if !errors.Is(err, refusal) {
				t.Errorf("Write() error = %v, want the change refused over what is there now", err)
			}
			checkContent(t, root, test.file, titled("done"))
			checkCommits(t, root, "by an earlier xp "+map[bool]string{true: "A ", false: "M "}[test.file == secondStory]+test.file)
			checkStatus(t, root, "")
		})
	}
}

func TestHooksThatChangeWhileTheyRunRefuseTheWrite(t *testing.T) {
	store, root, preCommit := twoProjects(t)
	inTheFirstHooks(t, preCommit, func(*standin.Call) {
		gittest.WriteFile(t, filepath.Join(root, hooksFile), "repos: []\n")
	})

	err := write(store, "more", story, before+"more\n")

	if err == nil || !strings.Contains(err.Error(), "are not the ones that the person accepted") {
		t.Errorf("Write() error = %v, want it refused until the person sees the other hooks", err)
	}
	checkContent(t, root, story, before)
}

func TestWhatArrivesFromTheRemoteWhileTheHooksRunIsInTheChange(t *testing.T) {
	here, there, _ := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.mustSync(t)
	there.mustSync(t)
	mustWrite(t, there.Store, "there", story, before+"there\n")
	there.mustExchange(t)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	preCommit := gittest.FalsePreCommit(t)
	gitstore.WaitForALockOnly(t, 10*time.Second)
	inTheFirstHooks(t, preCommit, func(*standin.Call) {
		if out := here.Exchange(); out.Arrived != 1 || out.Reason != "" {
			t.Errorf("Exchange() while the hooks run = %+v, want the commit of the other host", out)
		}
	})

	if err := here.WithHooks(true).Write("sample", appendTo(story, "here", &atomic.Int32{}), noAnswer); err != nil {
		t.Fatal(err)
	}

	checkContent(t, here.root, story, before+"there\nhere\n")
	here.mustExchange(t)
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestAProcessThatDiesAtAnyStepLeavesTheRecordsWholeAndNobodyWaiting(t *testing.T) {
	const line = "- dies 0"
	for name, dies := range map[string]func(t *testing.T, root, preCommit string, die func()) (letGo func()){
		"while the hooks run": func(t *testing.T, _, preCommit string, die func()) func() {
			let := make(chan struct{})
			inTheFirstHooks(t, preCommit, func(call *standin.Call) {
				die()
				// Where a program outlives the xp that started it, this hook does.
				<-let
			})
			return sync.OnceFunc(func() { close(let) })
		},
		"right before the commit": func(t *testing.T, _, _ string, die func()) func() {
			var once sync.Once
			beforeTheCommitOfXP(t, func(*standin.Call) (then standin.Then) {
				then = standin.GoOn
				once.Do(func() {
					die()
					then = standin.Exit(1)
				})
				return then
			})
			return func() {}
		},
		"right after the commit": func(t *testing.T, _, _ string, die func()) func() {
			git := gittest.RealGit(t)
			var once sync.Once
			beforeTheCommitOfXP(t, func(call *standin.Call) (then standin.Then) {
				then = standin.GoOn
				once.Do(func() {
					then = asGit(call, git)
					die()
				})
				return then
			})
			return func() {}
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := twoProjects(t)
			mustWrite(t, store.WithHooks(false), "create story", secondStory, before)
			t.Setenv(writerHooks, "accepted")
			process, output := writerProcess(root, "dies", 1)
			came, dead := make(chan struct{}), make(chan struct{})
			letGo := dies(t, root, preCommit, func() {
				close(came)
				<-dead
			})
			defer letGo()
			if err := process.Start(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-came:
			case <-time.After(time.Minute):
				t.Error("the process did not come to where it dies")
			}
			if err := process.Process.Kill(); err != nil {
				t.Error(err)
			}
			close(dead)
			_ = process.Wait()
			if strings.Contains(output.String(), "written") {
				t.Fatalf("the process ended its write:\n%s", output)
			}

			if name == "while the hooks run" {
				if !system.Windows() {
					restore := gitstore.GiveUpOnTheLockAfter(50 * time.Millisecond)
					err := write(store, "behind the hook", secondStory, titled("b"))
					restore()
					checkRefusal(t, err, "which took the lock of the project acme/repo/sample in "+root, "ended, and what holds it now is something that it started")
				}
				if err := writeIn(store.WithHooks(false), "other", "another project", storyOfOther, before+"other\n"); err != nil {
					t.Errorf("the write of another project: %v", err)
				}
			}
			letGo()
			mustWrite(t, store, "the next one", "sample/stories/S003.md", before)

			for _, file := range []string{story, secondStory} {
				content := contentOf(t, store.Path(file))
				if whole := content == before || content == before+line+"\n"; !whole || content != contentOf(t, store.Path(story)) {
					t.Errorf("%s has %q, want it whole, and as the other of the same change", file, content)
				}
			}
			if wrote := strings.Contains(contentOf(t, store.Path(story)), line); wrote == (name == "while the hooks run") {
				t.Errorf("the change is in the records: %v, for a process that died %s", wrote, name)
			}
			checkStatus(t, root, "")
			checkNoCheckIsLeft(t, root)
			gittest.Git(t, root, "fsck", "--strict")
		})
	}
}

func TestWhatAKilledCheckOfAnyProjectLeftIsTakenOutAndOneInCourseIsNot(t *testing.T) {
	store, root := sample(t)
	left, inCourse := filepath.Join(root, ".git", "xp-check-1"), filepath.Join(root, ".git", "xp-check-2")
	for _, folder := range []string{left, inCourse} {
		gittest.WriteFile(t, filepath.Join(folder, "S001.md"), gittest.Secret)
	}
	defer hold(t, host{store, root}, "xp-lock-2")()

	mustWrite(t, store, "more", story, before+"more\n")

	if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("what was refused is still there (%v)", err)
	}
	if _, err := os.Stat(inCourse); err != nil {
		t.Errorf("the check in course of another project: %v, want it left", err)
	}
}

func TestWhileTheHooksOfANewProjectRunNobodyElseWrites(t *testing.T) {
	store, root, preCommit := twoProjects(t)
	gitstore.WaitForALockOnly(t, 50*time.Millisecond)
	var meanwhile error
	inTheFirstHooks(t, preCommit, func(*standin.Call) { meanwhile = write(store, "meanwhile", story, titled("b")) })

	err := store.Create("third", func(fs.FS) (gitstore.Change, error) {
		return gitstore.Change{Message: "third: created", Files: []records.File{{Path: "third/project.md", Content: []byte("---\n---\n")}}}, nil
	}, noAnswer)

	if err != nil {
		t.Errorf("Create() error = %v", err)
	}
	checkRefusal(t, meanwhile, "in acme/repo/third) has held the lock of the records")
	if got := commits(t, root); !slices.Contains(got, "third: created A third/project.md") {
		t.Errorf("the commits are %q, want the one of the new project", got)
	}
}
