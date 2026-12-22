package gitstore_test

import (
	"io/fs"
	"os"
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

func TestOnWindowsARecordThatIsALinkIsNotWrittenOver(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	for name, link := range map[string]func(t *testing.T, store gitstore.Store, root string){
		"as git checks it out": func(t *testing.T, _ gitstore.Store, root string) {
			linkByHand(t, root, "sample/it01/S002.md", "S001.md")
		},
		"a link of the system": func(t *testing.T, store gitstore.Store, root string) {
			if err := os.Symlink("S001.md", store.Path("sample/it01/S002.md")); err != nil {
				t.Fatal(err)
			}
			gittest.Git(t, root, "add", ofRepository+"sample/it01/S002.md")
			gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a link by hand")
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			asOnTheSystem(t, root)
			link(t, store, root)
			was := commits(t, root)

			err := write(store, "over the link", "sample/it01/S002.md", before+"over\n")

			if says := store.Path("sample/it01/S002.md") + " is a link, which xp does not write over on Windows"; err == nil || !strings.Contains(err.Error(), says) ||
				!strings.Contains(err.Error(), "nothing was changed") {
				t.Errorf("Write() error = %v, want %q", err, says)
			}
			if mode := modeInGit(t, root, "sample/it01/S002.md"); mode != "120000" {
				t.Errorf("the link is %s in git", mode)
			}
			if now := commits(t, root); strings.Join(now, "\n") != strings.Join(was, "\n") {
				t.Errorf("commits = %v, want none more", now)
			}
			checkStatus(t, root, "")
		})
	}
}

func TestOnWindowsALinkInTheCodeOfASpikeThatMovesIsStillALink(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := twoIterationsWithASpike(t)
	asOnTheSystem(t, root)
	linkByHand(t, root, "sample/it01/K002/old/link", "main.go")

	err := store.Write("sample", func(fs.FS) (gitstore.Change, error) {
		return gitstore.Change{Message: "moved", Moves: []records.Move{{From: "sample/it01/K002", To: "sample/it02/K002"}}}, nil
	}, noAnswer)

	if err != nil {
		t.Fatal(err)
	}
	if mode := modeInGit(t, root, "sample/it02/K002/old/link"); mode != "120000" {
		t.Errorf("the link is %s in git", mode)
	}
	checkStatus(t, root, "")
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

func TestOnWindowsALinkThatAWriteLeavesAsItIsRefusesNothing(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := sample(t)
	asOnTheSystem(t, root)
	linkByHand(t, root, "sample/it01/S002.md", "S001.md")

	err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		link, err := fs.ReadFile(tree, "sample/it01/S002.md")
		_, _ = fs.ReadFile(tree, story)
		return gitstore.Change{Message: "more", Files: []records.File{{Path: "sample/it01/S002.md", Content: link}, {Path: story, Content: []byte(before + "more\n")}}}, err
	}, noAnswer)

	if err != nil {
		t.Errorf("Write() error = %v, want the link left as it is and the story written", err)
	}
	checkCommits(t, root, "more M "+story)
	if mode := modeInGit(t, root, "sample/it01/S002.md"); mode != "120000" {
		t.Errorf("the link is %s in git", mode)
	}
}
