package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestATextWithASecretOpensAgainWithItsLineAndIsWrittenWithoutIt(t *testing.T) {
	for command, done := range map[string]string{"edit 1": "Story 1: Story one", "edit text 1": "The text of story 1 is written"} {
		t.Run(command, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			gittest.AcceptHooks(t)
			seen := editorOfManyOpenings(t, adds(t, "", "\n"+gittest.Secret+"\n"), rewrites(t, "", func(text string) string {
				whole := strings.TrimSuffix(text, "\n")
				return whole[:strings.LastIndex(whole, "\n")+1]
			}))

			printed, status := atATerminal(t, checkout, "", command)

			checkSeen(t, printed, status, 0, done)
			lines := strings.Split(seen(2), "\n")
			if want := fmt.Sprintf("# xp: line %d: this line has a secret (gitleaks, rule false-rule); take it out", 1+slices.Index(lines, gittest.Secret)); !strings.HasPrefix(lines[1], want) {
				t.Errorf("the second opening showed\n%s\nwant %q", seen(2), want)
			}
			if strings.Contains(mustRead(t, recordPath("feature-a/it01/S001.md")), gittest.Secret) {
				t.Error("the secret was written")
			}
			checkDrafts(t)
		})
	}
}

func TestAFolderWithASecretIsKeptWithTheReasonAndNothingOfItIsWritten(t *testing.T) {
	checkout := projectToEdit(t)
	gittest.AcceptHooks(t)
	before := countCommits(t)
	standInEditor(t, changeOne(t), adds(t, "K004/probe.py", gittest.Secret+"\n"))

	_, stderr, status := runXP(t, checkout, "edit", "iteration", "1")

	checkSeen(t, stderr, status, 1, "K004/probe.py:1: this line has a secret (gitleaks, rule false-rule)", keptIn)
	if strings.Contains(stderr, gittest.Secret) || countCommits(t) != before+1 {
		t.Errorf("it printed\n%s\nand there are %d commits, want no secret and only the configuration of the hooks committed", stderr, countCommits(t)-before)
	}
	if kept := mustRead(t, filepath.Join(keptCopy(t, stderr), "S001.md")); !strings.Contains(kept, "Edited") {
		t.Errorf("the copy has\n%s\nwant what was saved", kept)
	}
}

func TestSetupDownloadsWhatAnAcceptedConfigurationNeedsAndTurnsOffHooksThatCannotRun(t *testing.T) {
	hooksAreOffered(t)
	checkout, root, calls := onANewHostWith(t, func(call *standin.Call) standin.Then {
		if _, err := os.Stat(call.Program + ".off"); err != nil {
			return standin.GoOn
		}
		call.Say("no network\n")
		return standin.Exit(3)
	})
	mustRun(t, checkout, "edit", "settings", "--program", "pre-commit="+preCommitOf(t))
	mustRun(t, checkout, "setup", "--accept-hooks")
	mustWrite(t, preCommitOf(t)+".off", "")
	mustWrite(t, filepath.Join(root, ".gitignore"), "mine\n")

	_, stderr, status := runXP(t, checkout, "create", "project", "feature-a")
	checkSeen(t, stderr, status, 1, "could not run", "no network", "xp setup --only hooks --decline-hooks")
	_, stderr, status = runXP(t, checkout, "setup")
	checkSeen(t, stderr, status, 1, "cannot run", "no network", "xp setup --only hooks --decline-hooks")

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "Declined the hooks on this machine\n")
	mustRun(t, checkout, "create", "project", "feature-a")
	if called := mustRead(t, calls); strings.Count(called, "install-hooks") != 2 {
		t.Errorf("pre-commit was called with\n%s\nwant the hooks downloaded when they were accepted and at the next setup", called)
	}
}
