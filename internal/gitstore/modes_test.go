package gitstore_test

import (
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// asOnTheSystem has git of the records take the modes as it does on the system that xp serves: Windows keeps no
// executable bit and no link in the folder, and git there knows it.
func asOnTheSystem(t *testing.T, root string) {
	t.Helper()
	if system.Windows() {
		gittest.Git(t, root, "config", "core.fileMode", "false")
		gittest.Git(t, root, "config", "core.symlinks", "false")
	}
}

// modeInGit answers the mode of the file in the last commit and in the index, which are the same.
func modeInGit(t *testing.T, root, file string) string {
	t.Helper()
	committed := strings.TrimSpace(gittest.Git(t, root, "ls-tree", "--format=%(objectmode)", "HEAD", ofRepository+file))
	staged, _, _ := strings.Cut(gittest.Git(t, root, "ls-files", "-s", ofRepository+file), " ")
	if committed != staged {
		t.Errorf("%s is %s in the last commit and %s in the index, want the same", file, committed, staged)
	}
	return committed
}

func writeMode(t *testing.T, store gitstore.Store, message, file string, executable bool) {
	t.Helper()
	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		content, err := fs.ReadFile(tree, file)
		return gitstore.Change{Message: message, Files: []records.File{{Path: file, Content: content, Executable: &executable}}}, err
	}, noAnswer)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
}

func TestTheModeOfTheCodeOfASpikeIsKeptInGitByEveryWrite(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		store, root := twoIterationsWithASpike(t)
		asOnTheSystem(t, root)
		const script = "sample/it01/K002/old/main.go"

		writeMode(t, store, "executable", script, true)
		if mode := modeInGit(t, root, script); mode != "100755" {
			t.Errorf("made executable, the script is %s in git", mode)
		}
		mustWrite(t, store, "changed", script, "new")
		if mode := modeInGit(t, root, script); mode != "100755" {
			t.Errorf("changed, the script is %s in git", mode)
		}
		err := store.Write("sample", func(fs.FS) (gitstore.Change, error) {
			return gitstore.Change{Message: "moved", Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}}}, nil
		}, noAnswer)
		if err != nil {
			t.Fatal(err)
		}
		moved := "sample/it02/K002/old/main.go"
		if mode := modeInGit(t, root, moved); mode != "100755" {
			t.Errorf("moved, the script is %s in git", mode)
		}
		writeMode(t, store, "not executable", moved, false)
		if mode := modeInGit(t, root, moved); mode != "100644" {
			t.Errorf("made not executable, the script is %s in git", mode)
		}
		mustWrite(t, store, "more", story, before+"more\n")

		checkCommits(t, root, "more M "+story, "not executable M "+moved, "moved D sample/it01/K002/README.md D "+script+" A sample/it02/K002/README.md A "+moved,
			"changed M "+script, "executable M "+script)
		checkStatus(t, root, "")
	})
}

func TestTheCodeOfASpikeIsAsExecutableAsGitSaysWhereTheFolderDoesNotTell(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		store, root := twoIterationsWithASpike(t)
		asOnTheSystem(t, root)
		const script = "sample/it01/K002/old/main.go"
		if system.Windows() {
			gittest.Git(t, root, "update-index", "--chmod=+x", ofRepository+script)
			gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "executable by hand")
			if err := os.Chmod(store.Path(script), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		writeMode(t, store, "executable", script, true)
		if executable, err := store.Executables([]string{script, "sample/it01/K002/README.md"}); err != nil ||
			!executable[script] || executable["sample/it01/K002/README.md"] {
			t.Errorf("Executables() = %v, %v, want the script alone", executable, err)
		}
	})
}

// linkByHand commits a link as git checks it out where the folder has no links: a file that holds where it leads.
func linkByHand(t *testing.T, root, file, leadsTo string) {
	t.Helper()
	byHand(t, root, file, leadsTo)
	object := strings.TrimSpace(gittest.Git(t, root, "hash-object", "-w", "--", ofRepository+file))
	gittest.Git(t, root, "update-index", "--add", "--cacheinfo", "120000,"+object+","+ofRepository+file)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a link by hand")
}

// linkOfTheSystem commits a link that the folder holds as one.
func linkOfTheSystem(t *testing.T, store gitstore.Store, root, file, leadsTo string) {
	t.Helper()
	if err := os.Symlink(leadsTo, store.Path(file)); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, root, "add", ofRepository+file)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a link by hand")
}

// writesOverLink are the ways a write reaches the record that is a link, each as the change that a plan answers.
func writesOverLink(record string) map[string]gitstore.Change {
	moved := "sample/it02/" + path.Base(record)
	return map[string]gitstore.Change{
		"where it is": {Files: []records.File{{Path: record, Content: []byte(before + "over\n")}}},
		"where it is moved to": {
			Moves: []records.Move{{From: record, To: moved}},
			Files: []records.File{{Path: moved, Content: []byte(before + "over\n")}},
		},
	}
}

func TestARecordThatIsALinkIsNotWrittenOver(t *testing.T) {
	const record = "sample/it01/S003.md"
	for name, change := range writesOverLink(record) {
		t.Run(name, func(t *testing.T) {
			gittest.HereAndOnWindows(t, func(t *testing.T) {
				store, root := twoIterationsWithASpike(t)
				asOnTheSystem(t, root)
				linkOfTheSystem(t, store, root, record, "S001.md")
				was := commits(t, root)

				err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
					_, err := fs.ReadFile(tree, record)
					change.Message = "over the link"
					return change, err
				}, noAnswer)

				checkRefusedOverLink(t, err, store.Path(record))
				if leadsTo, err := os.Readlink(store.Path(record)); leadsTo != "S001.md" {
					t.Errorf("the link leads to %q (%v) in the folder, want it as it was", leadsTo, err)
				}
				checkContent(t, root, story, before)
				checkLinkInGit(t, root, record, was)
			})
		})
	}
}

func checkRefusedOverLink(t *testing.T, err error, file string) {
	t.Helper()
	says := file + " is a link, which xp does not write over, so nothing was changed; write the file that it leads to, or take the link out with git, and try again"
	if err == nil || err.Error() != says {
		t.Errorf("Write() error = %v, want %q", err, says)
	}
}

func checkLinkInGit(t *testing.T, root, file string, was []string) {
	t.Helper()
	if mode := modeInGit(t, root, file); mode != "120000" {
		t.Errorf("the link is %s in git", mode)
	}
	if now := commits(t, root); strings.Join(now, "\n") != strings.Join(was, "\n") {
		t.Errorf("commits = %v, want none more", now)
	}
	checkStatus(t, root, "")
}

func TestOnWindowsARecordThatGitChecksOutAsALinkIsNotWrittenOver(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	const record = "sample/it01/S003.md"
	for name, change := range writesOverLink(record) {
		t.Run(name, func(t *testing.T) {
			store, root := twoIterationsWithASpike(t)
			asOnTheSystem(t, root)
			linkByHand(t, root, record, "S001.md")
			was := commits(t, root)

			err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				_, err := fs.ReadFile(tree, record)
				change.Message = "over the link"
				return change, err
			}, noAnswer)

			checkRefusedOverLink(t, err, store.Path(record))
			checkContent(t, root, record, "S001.md")
			checkLinkInGit(t, root, record, was)
		})
	}
}

// aLink commits a link as git checks it out on the system that xp serves.
func aLink(t *testing.T, store gitstore.Store, root, file, leadsTo string) {
	t.Helper()
	if system.Windows() {
		linkByHand(t, root, file, leadsTo)
		return
	}
	linkOfTheSystem(t, store, root, file, leadsTo)
}

func TestALinkInTheCodeOfASpikeThatMovesIsStillALink(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		store, root := twoIterationsWithASpike(t)
		asOnTheSystem(t, root)
		aLink(t, store, root, "sample/it01/K002/old/link", "main.go")

		err := store.Write("sample", func(fs.FS) (gitstore.Change, error) {
			return gitstore.Change{Message: "moved", Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}}}, nil
		}, noAnswer)

		if err != nil {
			t.Fatal(err)
		}
		if mode := modeInGit(t, root, "sample/it02/K002/old/link"); mode != "120000" {
			t.Errorf("the link is %s in git", mode)
		}
		if !system.Windows() {
			if leadsTo, err := os.Readlink(store.Path("sample/it02/K002/old/link")); leadsTo != "main.go" {
				t.Errorf("the link leads to %q (%v) in the folder, want it as it was", leadsTo, err)
			}
		}
		checkStatus(t, root, "")
	})
}

func TestOnWindowsAWriteWhoseCommitLandedStandsWhenTheIndexOfThePersonCannotFollow(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := twoIterationsWithASpike(t)
	asOnTheSystem(t, root)
	const script = "sample/it01/K002/old/main.go"
	gittest.BeforeGit(t, "reset", standin.Fail("fatal: refused\n", 128))

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, err := fs.ReadFile(tree, script)
		return gitstore.Change{Message: "executable", Files: []records.File{{Path: script, Content: []byte("new"), Executable: new(true)}}}, err
	}, noAnswer)

	if err != nil {
		t.Errorf("Write() error = %v, want the write to stand", err)
	}
	checkContent(t, root, script, "new")
	checkCommits(t, root, "executable M "+script)
	if mode := strings.TrimSpace(gittest.Git(t, root, "ls-tree", "--format=%(objectmode)", "HEAD", ofRepository+script)); mode != "100755" {
		t.Errorf("the script is %s in the last commit", mode)
	}
}

func TestALinkThatAWriteLeavesAsItIsRefusesNothing(t *testing.T) {
	const record = "sample/it01/S002.md"
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		store, root := sample(t)
		asOnTheSystem(t, root)
		aLink(t, store, root, record, "S001.md")

		err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
			link, err := fs.ReadFile(tree, record)
			_, _ = fs.ReadFile(tree, story)
			return gitstore.Change{Message: "more", Files: []records.File{{Path: record, Content: link}, {Path: story, Content: []byte(before + "more\n")}}}, err
		}, noAnswer)

		if err != nil {
			t.Errorf("Write() error = %v, want the link left as it is and the story written", err)
		}
		checkCommits(t, root, "more M "+story)
		if mode := modeInGit(t, root, record); mode != "120000" {
			t.Errorf("the link is %s in git", mode)
		}
		checkStatus(t, root, "")
	})
}
