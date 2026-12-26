package gitstore_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// The secret is what a person saves after the hooks looked, and before git takes the file.
func TestWhatIsSavedInTheMomentOfTheCommitIsNotRecordedUnseen(t *testing.T) {
	const (
		script = "sample/it01/K002/old/main.go"
		moved  = "sample/it02/K002/old/main.go"
	)
	other := func(fs.FS) (gitstore.Change, error) {
		return gitstore.Change{Message: "other", Files: []records.File{{Path: "sample/it01/S009.md", Content: []byte(before)}}}, nil
	}
	for name, test := range map[string]struct {
		byHand map[string]string
		change func(fs.FS) (gitstore.Change, error)
		// Which file is saved, and what git has of it after the moment.
		file, recorded string
		// What is saved is then taken by the same write, after the hooks looked at it.
		isSeenLater bool
	}{
		"of a record changed by hand": {map[string]string{story: before + "by hand\n"}, other, story, before + "by hand\n", false},
		"of one that the hooks correct": {
			map[string]string{story: before + "by hand  \n"}, other, story, before + "by hand\n", false,
		},
		"of code changed by hand, which is no text": {map[string]string{script: "a\r\n\x00\xff"}, other, script, "a\r\n\x00\xff", true},
		"of the rules at the root":                  {map[string]string{"../../.gitignore": "*.tmp\n"}, other, "../../.gitignore", "*.tmp\n", true},
		"of a record that xp writes": {nil, func(tree fs.FS) (gitstore.Change, error) {
			_, err := fs.ReadFile(tree, story)
			return gitstore.Change{Message: "by xp", Files: []records.File{{Path: story, Content: []byte(before + "by xp\n")}}}, err
		}, story, before + "by xp\n", false},
		"of code that xp moves": {nil, func(fs.FS) (gitstore.Change, error) {
			return gitstore.Change{Message: "move", Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}}}, nil
		}, moved, "old", false},
	} {
		for _, moment := range []string{"add --force", "commit --quiet"} {
			t.Run(name+" before "+moment, func(t *testing.T) {
				gittest.HereAndOnWindows(t, func(t *testing.T) {
					store, root := twoIterationsWithASpike(t)
					asOnTheSystem(t, root)
					writeMode(t, store, "executable", script, true)
					prepare(t, store, hooksFile, markdownFile)
					gittest.AcceptHooksAsTheyAre(t, root)
					gittest.FalsePreCommit(t)
					store = store.WithHooks(true)
					for file, content := range test.byHand {
						byHand(t, root, file, content)
					}
					saved := gittest.Secret + "\n"
					if test.isSeenLater {
						saved = "*.later\n"
					}
					var once sync.Once
					gittest.BeforeGit(t, moment, func(call *standin.Call) standin.Then {
						if !strings.Contains(call.Dir, "xp-check") {
							once.Do(func() { byHand(t, root, test.file, saved) })
						}
						return standin.GoOn
					})

					if err := store.Write("sample", test.change, noAnswer); err != nil {
						t.Fatalf("Write() error = %v", err)
					}

					checkContent(t, root, test.file, saved)
					inGit := filepath.ToSlash(filepath.Join(ofRepository, test.file))
					want, status := []string{test.recorded}, " M "+inGit+"\n"
					if test.isSeenLater {
						want, status = []string{saved, test.recorded}, ""
					}
					var got []string
					for _, commit := range strings.Fields(gittest.Git(t, root, "log", "--format=%H", fmt.Sprintf("--max-count=%d", len(want)), "--", inGit)) {
						got = append(got, gittest.Git(t, root, "show", commit+":"+inGit))
					}
					if !slices.Equal(got, want) {
						t.Errorf("git has %q of the file, the newest first, want what the hooks saw, %q", got, want)
					}
					checkNowhere(t, root, gittest.Secret, "")
					if test.file == moved || test.file == script {
						if mode := modeInGit(t, root, test.file); mode != "100755" {
							t.Errorf("the mode in git is %s, want the one that it had", mode)
						}
					}
					checkStatus(t, root, status)
					if left, err := filepath.Glob(filepath.Join(root, ".git", "xp-c*")); err != nil || len(left) > 0 {
						t.Errorf("left in the folder of git: %v (%v)", left, err)
					}
				})
			})
		}
	}
}

func TestTheLineEndingsAreRecordedAsTheAttributesOfThePersonSayAlsoWithTheHooks(t *testing.T) {
	for name, isCommitted := range map[string]bool{"committed": true, "in the folder alone": false} {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			gittest.WriteFile(t, filepath.Join(root, "acme", ".gitattributes"), "*.md text\n")
			if isCommitted {
				commitByPerson(t, root, "acme/.gitattributes")
			}
			byHand(t, root, story, strings.ReplaceAll(before, "\n", "\r\n"))
			byHand(t, root, secondStory, strings.ReplaceAll(before, "\n", "\r\n"))

			mustWrite(t, store, "other", "sample/it01/S009.md", before)

			if got := gittest.Git(t, root, "show", "HEAD:"+ofRepository+secondStory); got != before {
				t.Errorf("git has %q, want the line endings that the attributes ask for", got)
			}
		})
	}
}

func TestAMoveKeepsWhatGitHasOfAFileWhateverItsAttributes(t *testing.T) {
	const crlf = "---\r\ntitle: a\r\nstatus: pending\r\n---\r\n"
	quoted := "\"a\\é.md"
	if system.Windows() {
		// Git quotes also a letter that is not of ASCII, and Windows has no name with the others.
		quoted = "é.md"
	}
	for name, test := range map[string]struct {
		attributes, file, content string
		// Added after the file was committed, so that git has the file as it is in the folder.
		isLater bool
	}{
		"of another encoding":                {"*.ps1 text working-tree-encoding=UTF-16LE eol=lf\n", "a.ps1", "h\x00i\x00!\x00\n\x00", false},
		"of one with an odd length in git":   {"*.ps1 text working-tree-encoding=UTF-16LE eol=lf\n", "a.ps1", "h\x00i\x00!\x00", false},
		"of one that begins with a mark":     {"*.ps1 text working-tree-encoding=UTF-16\n", "a.ps1", "\xff\xfeh\x00i\x00\n\x00", false},
		"of letters of one byte":             {"*.ps1 text working-tree-encoding=ISO-8859-1\n", "a.ps1", "caf\xe9\n", false},
		"of text with the ends of Windows":   {"*.md text\n", "notes.md", crlf, false},
		"of text that was there before them": {"*.md text\n", "notes.md", crlf, true},
		"of text that git tells by itself":   {"* text=auto\n", "notes.md", crlf, true},
		"of a name that git quotes":          {"*.md text\n", quoted, crlf, false},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := twoIterationsWithASpike(t)
			prepare(t, store, hooksFile, markdownFile)
			gittest.AcceptHooksAsTheyAre(t, root)
			preCommit := gittest.FalsePreCommit(t)
			from, to := "sample/it01/K002/", "sample/it02/K002/"
			attributes := func() { byHand(t, root, from+".gitattributes", test.attributes) }
			if !test.isLater {
				attributes()
			}
			byHand(t, root, from+test.file, test.content)
			mustWrite(t, store, "other", story, titled("b"))
			if test.isLater {
				attributes()
				mustWrite(t, store, "another", story, titled("c"))
			}
			object := func(folder string) string {
				return gittest.Git(t, root, "rev-parse", "HEAD:"+ofRepository+folder+test.file)
			}
			was := object(from)

			err := store.WithHooks(true).Write("sample", func(fs.FS) (gitstore.Change, error) {
				return gitstore.Change{Message: "move", Moves: []records.Move{{From: strings.TrimSuffix(from, "/"), To: strings.TrimSuffix(to, "/")}}}, nil
			}, noAnswer)

			if err != nil {
				t.Fatalf("Write() error = %v", err)
			}
			if !test.isLater && object(to) != was {
				t.Errorf("git has %q of the file that moved, want what it had", gittest.Git(t, root, "show", "HEAD:"+ofRepository+to+test.file))
			}
			checkContent(t, root, to+test.file, test.content)
			checkStatus(t, root, "")
			checkHookCalls(t, preCommit)
		})
	}
}

func TestWhatIsSavedInTheMomentOfTheConclusionOfAMergeIsNotRecordedUnseen(t *testing.T) {
	for _, moment := range []string{"add --force", "commit --quiet --no-verify"} {
		t.Run(moment, func(t *testing.T) {
			here, _ := inConflict(t)
			prepare(t, here.Store, hooksFile, markdownFile)
			gittest.AcceptHooksAsTheyAre(t, here.root)
			gittest.FalsePreCommit(t)
			here.Store = here.WithHooks(true)
			if out := here.Sync(); len(out.Conflicts) != 1 {
				t.Fatalf("Sync() = %+v, want a merge with one conflict", out)
			}
			solved := dated("both", "pending", "2026-01-02", "a")
			byHand(t, here.root, story, solved)
			var once sync.Once
			gittest.BeforeGit(t, moment, func(call *standin.Call) standin.Then {
				if !strings.Contains(call.Dir, "xp-check") {
					once.Do(func() { byHand(t, here.root, story, gittest.Secret+"\n") })
				}
				return standin.GoOn
			})

			if out := here.Sync(); !out.Concluded {
				t.Fatalf("Sync() = %+v, want the merge concluded", out)
			}

			checkContent(t, here.root, story, gittest.Secret+"\n")
			if got := here.git(t, "show", "HEAD:"+ofRepository+story); strings.TrimSpace(got) != strings.TrimSpace(solved) {
				t.Errorf("git has %q, want what the hooks saw", got)
			}
			checkNowhere(t, here.root, gittest.Secret, "")
		})
	}
}

func TestAFileSavedBackAsItWasCommittedAndThenAgainStopsNothing(t *testing.T) {
	// It is after git told of the change, and before the file is read for the commit.
	for name, test := range map[string]struct {
		hooks bool
		read  string
	}{"with the hooks": {true, "ls-tree -r"}, "without them": {false, "add --force"}} {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			byHand(t, root, story, before+"by hand\n")
			var back, again sync.Once
			var isCommitting atomic.Bool
			gittest.BeforeGit(t, test.read, func(*standin.Call) standin.Then {
				back.Do(func() { byHand(t, root, story, before) })
				return standin.GoOn
			})
			gittest.BeforeGit(t, "commit --quiet --only", func(*standin.Call) standin.Then {
				isCommitting.Store(true)
				return standin.GoOn
			})
			gittest.BeforeGit(t, "status", func(*standin.Call) standin.Then {
				if isCommitting.Load() {
					again.Do(func() { byHand(t, root, story, before+"again\n") })
				}
				return standin.GoOn
			})

			if err := write(store.WithHooks(test.hooks), "other", secondStory, before); err != nil {
				t.Errorf("Write() error = %v", err)
			}

			checkContent(t, root, story, before+"again\n")
			checkCommits(t, root, "other A "+secondStory, "sample it01: S001 changed by hand M "+story)
			checkStatus(t, root, "")
		})
	}
}

func TestAMoveKeepsTheLinksInTheCodeOfASpikeWhereverTheyLead(t *testing.T) {
	const from, to = "sample/it01/K002", "sample/it02/K002"
	store, root := twoIterationsWithASpike(t)
	links := map[string]string{
		"folder": "old", "file": "old/main.go", "nothing": "gone", "out": "../S001.md", "whole": filepath.ToSlash(store.Path(story)),
	}
	for name, target := range links {
		if err := os.Symlink(target, store.Path(from, name)); err != nil && system.Windows() {
			t.Skip("this Windows lets no link be made")
		} else if err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, store, "other", story, titled("b"))
	prepare(t, store, hooksFile, markdownFile)
	gittest.AcceptHooksAsTheyAre(t, root)
	preCommit := gittest.FalsePreCommit(t)
	was := gittest.Git(t, root, "ls-tree", "-r", "HEAD:"+ofRepository+from)
	if strings.Count(was, "120000 ") != len(links) {
		t.Fatalf("git has\n%s\nwant the %d links", was, len(links))
	}

	err := store.WithHooks(true).Write("sample", func(fs.FS) (gitstore.Change, error) {
		return gitstore.Change{Message: "move", Moves: []records.Move{{From: from, To: to}}}, nil
	}, noAnswer)

	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if got := gittest.Git(t, root, "ls-tree", "-r", "HEAD:"+ofRepository+to); got != was {
		t.Errorf("git has\n%s\nwant what it had\n%s", got, was)
	}
	checkStatus(t, root, "")
	checkHookCalls(t, preCommit)
}

func TestWhatGitShowsAsChangedAndCannotCommitIsNamed(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	const inside = "sample/it01/K002/lib"
	byHand(t, root, inside+"/a.txt", "a")
	another := store.Path(inside)
	gittest.Git(t, another, "init", "--quiet")
	gittest.Git(t, another, "add", "a.txt")
	gittest.Git(t, another, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a")
	commitByPerson(t, root, ofRepository+inside)
	byHand(t, root, inside+"/a.txt", "b")

	err := write(store, "other", story, titled("b"))

	if err == nil || !strings.Contains(err.Error(), "nothing to commit") || !strings.Contains(err.Error(), another) || strings.Contains(err.Error(), "kept changing") {
		t.Errorf("Write() error = %v, want it to name %s, which git cannot commit", err, another)
	}
	checkContent(t, root, story, before)
}

func TestWithTheHooksAChangedRepositoryInTheCodeOfASpikeIsNamedUntilThePersonCommitsIt(t *testing.T) {
	const from, to = "sample/it01/K002", "sample/it02/K002"
	commitInside := func(t *testing.T, another string) {
		gittest.Git(t, another, "add", "a.txt")
		gittest.Git(t, another, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a")
	}
	for name, test := range map[string]struct {
		change func(t *testing.T, another string)
		// What the person does inside, before they commit the folder in the records.
		solve  func(t *testing.T, another string)
		isGone bool
	}{
		"a file inside": {func(t *testing.T, another string) { gittest.WriteFile(t, filepath.Join(another, "a.txt"), "b") }, commitInside, false},
		"a commit inside": {func(t *testing.T, another string) {
			gittest.WriteFile(t, filepath.Join(another, "a.txt"), "b")
			commitInside(t, another)
		}, nil, false},
		"the folder gone": {func(t *testing.T, another string) {
			if err := os.RemoveAll(another); err != nil {
				t.Fatal(err)
			}
		}, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := twoIterationsWithASpike(t)
			another := store.Path(from, "lib")
			gittest.WriteFile(t, filepath.Join(another, "a.txt"), "a")
			gittest.Git(t, another, "init", "--quiet")
			commitInside(t, another)
			commitByPerson(t, root, ofRepository+from+"/lib")
			prepare(t, store, hooksFile, markdownFile)
			gittest.AcceptHooksAsTheyAre(t, root)
			gittest.FalsePreCommit(t)
			store = store.WithHooks(true)
			test.change(t, another)
			was := commits(t, root)
			move := func() error {
				return store.Write("sample", func(fs.FS) (gitstore.Change, error) {
					return gitstore.Change{Message: "move", Moves: []records.Move{{From: from, To: to}}}, nil
				}, noAnswer)
			}

			for _, err := range []error{write(store, "other", story, titled("b")), move()} {
				if err == nil {
					t.Fatal("the write was not refused")
				}
				for _, want := range []string{another, "so nothing was written", "with git in " + root, "try again"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("Write() error = %v, want %q in it", err, want)
					}
				}
			}

			checkContent(t, root, story, before)
			if now := commits(t, root); !slices.Equal(now, was) {
				t.Errorf("commits = %q, want none more than %q", now, was)
			}
			if test.solve != nil {
				test.solve(t, another)
			}
			commitByPerson(t, root, ofRepository+from+"/lib")
			mustWrite(t, store, "other", story, titled("b"))
			if err := move(); err != nil {
				t.Errorf("the move after the person committed the folder: %v", err)
			}
			held := gittest.Git(t, root, "ls-tree", "-r", "HEAD:"+ofRepository+to)
			if strings.Contains(held, "160000 commit") == test.isGone {
				t.Errorf("git has\n%s\nwant the other repository there: %v", held, !test.isGone)
			}
			checkStatus(t, root, "")
		})
	}
}
