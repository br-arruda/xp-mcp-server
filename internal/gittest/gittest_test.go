package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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

func TestWhatComesBeforeGitIsAtThePathThatGitHadAndGoesWithItsTest(t *testing.T) {
	IsolateOnANewHost(t)
	checkout := NewCheckout(t, "")
	path := pathOfGit(t)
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

func TestOnAnIsolatedHostTheFolderOfTheUserAndTheGitFoundFirstAreOfTheTest(t *testing.T) {
	outside := pathOfGit(t)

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
	if found := pathOfGit(t); filepath.Dir(found) != first || found == outside || !strings.HasPrefix(Git(t, "", "--version"), "git version") {
		t.Errorf("git is found at %s, want it in %s, the first folder of the PATH, and to answer as git", found, first)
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
