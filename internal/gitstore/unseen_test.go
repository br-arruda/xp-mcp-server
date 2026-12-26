package gitstore_test

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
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
