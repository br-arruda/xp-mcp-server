package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}

func goesOn(*standin.Call) standin.Then { return standin.GoOn }

func TestAGitOutsideTheFoldersOfTheTestIsRefusedAndLeftAsItIs(t *testing.T) {
	IsolateOnANewHost(t)
	outside := t.TempDir()
	ofTheMachine := filepath.Join(outside, filepath.Base(pathOfGit(t)))
	if err := os.WriteFile(ofTheMachine, []byte("the git of the machine"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", outside+string(os.PathListSeparator)+os.Getenv("PATH"))

	err := beforeGit(t, "fetch", goesOn)

	if err == nil || !strings.Contains(err.Error(), ofTheMachine) {
		t.Errorf("BeforeGit with %s first in the PATH: %v, want it refused by its path", ofTheMachine, err)
	}
	content, readErr := os.ReadFile(ofTheMachine)
	entries, listErr := os.ReadDir(outside)
	if readErr != nil || listErr != nil || string(content) != "the git of the machine" || len(entries) != 1 {
		t.Errorf("the folder outside the test has %v and its git is %q (%v, %v), want both as they were", entries, content, readErr, listErr)
	}
}

func TestWhatComesBeforeGitIsInTheFolderOfTheTestAndGoesWithItsTest(t *testing.T) {
	IsolateOnANewHost(t)
	checkout := NewCheckout(t, "")
	path := standin.Named(filepath.Join(filepath.SplitList(os.Getenv("PATH"))[0], "git"))
	calls := 0
	t.Run("before", func(t *testing.T) {
		BeforeGit(t, "status", func(call *standin.Call) standin.Then {
			calls++
			call.Say("before git\n")
			return standin.GoOn
		})
		BeforeGit(t, "*", func(*standin.Call) standin.Then { calls += 10; return standin.GoOn })
		WriteFile(t, filepath.Join(checkout, "new"), "")

		said := Git(t, checkout, "-c", "core.quotePath=false", "status", "--short")

		if said != "before git\n?? new\n" || calls != 11 || pathOfGit(t) != path {
			t.Errorf("git said %q after %d calls and is at %s, want what came before it and then its own answer, once each, at %s", said, calls, pathOfGit(t), path)
		}
	})

	said := Git(t, checkout, "-c", "core.quotePath=false", "status", "--short")

	if said != "?? new\n" || calls != 11 || pathOfGit(t) != path {
		t.Errorf("after the test that came before it git said %q after %d calls and is at %s, want only its own answer at %s", said, calls, pathOfGit(t), path)
	}
}

func TestOnAnIsolatedHostTheFolderOfTheUserAndTheFirstFolderOfThePATHAreOfTheTest(t *testing.T) {
	home := IsolateOnANewHost(t)

	ofGo, err := os.UserHomeDir()
	ofXP, errOfXP := userhome.Folder()
	if ofGo != home || ofXP != home || err != nil || errOfXP != nil {
		t.Errorf("the folder of the user is %q for Go (%v) and %q for xp (%v), want %q", ofGo, err, ofXP, errOfXP, home)
	}
	// cmd and PowerShell set no HOME.
	if _, set := os.LookupEnv("HOME"); set != (runtime.GOOS != "windows") {
		t.Errorf("HOME is set: %t, want it set everywhere but on Windows", set)
	}
	first := filepath.SplitList(os.Getenv("PATH"))[0]
	if mine, err := gitOfThisTest(t); err != nil || filepath.Dir(mine.at) != first || !strings.HasPrefix(Git(t, "", "--version"), "git version") {
		t.Errorf("the folder of the test is %v (%v), want %s, the first folder of the PATH, and git to answer as git", mine, err, first)
	}
	again := IsolateOnANewHost(t)
	if found := pathOfGit(t); again == home || !strings.HasPrefix(Git(t, "", "--version"), "git version") {
		t.Errorf("isolated again, the home is %s and git is found at %s, want another home and a git that answers", again, found)
	}
}

func TestAFalsePreCommitThatWasKilledWhileItAskedGitGoesNoFurther(t *testing.T) {
	IsolateOnANewHost(t)
	checkout := NewCheckout(t, "")
	WriteFile(t, filepath.Join(checkout, ".pre-commit-config.yaml"), "repos: []\n")
	preCommit := FalsePreCommit(t)
	played := false
	DuringTheHooks(t, preCommit, func(*standin.Call) { played = true })
	BeforeGit(t, "--cached --name-only", standin.KillTheCaller)
	ended := make(chan bool)
	afterARun = func() { close(ended) }
	t.Cleanup(func() { afterARun = func() {} })
	cmd := exec.Command("pre-commit", "run")
	cmd.Dir = checkout

	err := cmd.Run()

	<-ended
	if calls := HookCalls(t, preCommit); err == nil || len(calls) != 0 || played {
		t.Errorf("the false pre-commit ended with %v, noted %q and played: %v, want it killed with no call noted and nothing played", err, calls, played)
	}
}

// The remote is served by a git of its own, which takes nothing of what the one that pushes was given in its arguments.
func TestNoGitOfATestCleansItsRepositoryNorTheRemote(t *testing.T) {
	IsolateOnANewHost(t)
	checkout, remote := NewCheckout(t, ""), filepath.Join(t.TempDir(), "remote.git")
	Git(t, "", "init", "--quiet", "--bare", remote)
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)

	Git(t, checkout, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--allow-empty", "--message", "one")
	Git(t, checkout, "push", "--quiet", remote, "HEAD:refs/heads/main")

	content, err := os.ReadFile(trace)
	if ran := string(content); err != nil || !strings.Contains(ran, "receive-pack") || strings.Contains(ran, "maintenance") || strings.Contains(ran, "gc --auto") {
		t.Errorf("git ran\n%s\n(%v), want the commit and the push with no cleaning after them", ran, err)
	}
}

// A stand-in in front of git is one more process at each start, which the tests pay thousands of times.
func TestWithNoPlayTheTestAndXPStartTheGitOfTheMachineAndNoStandIn(t *testing.T) {
	ofTheMachine := pathOfGit(t)

	home := IsolateFromTheUser(t)

	found := gitThatXPStarts(t, home)
	folder := filepath.SplitList(os.Getenv("PATH"))[0]
	entries, err := os.ReadDir(folder)
	if !program.Same(pathOfGit(t), ofTheMachine) || !program.Same(found.Kept, ofTheMachine) || !program.Same(found.Found, ofTheMachine) || err != nil || len(entries) != 0 {
		t.Errorf("the test starts %s, and xp %s, confirmed, with %s found; the folder of the test has %v (%v); want %s for all three and nothing in the folder",
			pathOfGit(t), found.Kept, found.Found, entries, err, ofTheMachine)
	}
}

func TestAPlayIsReachedByTheGitThatXPConfirmedBeforeIt(t *testing.T) {
	home := IsolateFromTheUser(t)
	checkout := NewCheckout(t, "")
	gitThatXPStarts(t, home)
	played := 0

	BeforeGit(t, "status", func(*standin.Call) standin.Then { played++; return standin.GoOn })

	found := gitThatXPStarts(t, home)
	output, err := program.Command(t.Context(), "git", "-C", checkout, "status", "--short").CombinedOutput()
	folder := filepath.SplitList(os.Getenv("PATH"))[0]
	if err != nil || played != 1 || filepath.Dir(found.Kept) != folder || found.State != program.InUse {
		t.Errorf("git status by xp: %v, %s; played %d times; xp confirmed %s (state %d), want it played once by the git in %s, in use",
			err, output, played, found.Kept, found.State, folder)
	}
}

// gitThatXPStarts is what xp finds of git on the host now, as it does on each command.
func gitThatXPStarts(t *testing.T, home string) program.Finding {
	t.Helper()
	read, err := config.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	program.Use(read.Programs)
	return program.Find("git")
}

func TestAHostIsolatedAfterAPlayStartsTheGitOfTheMachine(t *testing.T) {
	ofTheMachine := pathOfGit(t)
	IsolateFromTheUser(t)
	BeforeGit(t, "status", goesOn)

	home := IsolateFromTheUser(t)

	if found := gitThatXPStarts(t, home); !program.Same(pathOfGit(t), ofTheMachine) || !program.Same(found.Kept, ofTheMachine) || found.State != program.InUse {
		t.Errorf("isolated again, the test starts %s, and xp %s (state %d), want %s, in use", pathOfGit(t), found.Kept, found.State, ofTheMachine)
	}
}

// Windows looks for a program by its name first in the folder where the test runs, and an entry "." of the PATH makes the
// other systems do the same.
func TestAGitOfItsOwnStandsBeforeTheGitOfTheMachineAlsoWhereItIsPutInTheFolderWhereTheTestRuns(t *testing.T) {
	IsolateOnANewHost(t)
	want, folder := Git(t, "", "--version"), t.TempDir()
	t.Chdir(folder)
	t.Setenv("PATH", "."+string(os.PathListSeparator)+os.Getenv("PATH"))

	path := GitOfItsOwn(t, folder)

	if said, err := exec.Command(path, "--version").CombinedOutput(); err != nil || string(said) != want {
		t.Errorf("%s --version said %q (%v), want %q", path, said, err, want)
	}
}
