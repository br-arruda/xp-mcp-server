package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func withLaterModel(t *testing.T) (checkout, root string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	root = filepath.Join(gittest.Home(), ".local", "share", "xp")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "7\nxp 0.10.0\n")
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	return checkout, root
}

func TestTheHooksThatThePersonAcceptedStayAcceptedWhenTheModelOfTheRecordsIsRaised(t *testing.T) {
	for name, raise := range map[string]func(t *testing.T, checkout string){
		"by a command": func(t *testing.T, checkout string) { mustRun(t, checkout, "edit", "--priority", "insane", "1") },
		"by hand": func(t *testing.T, _ string) {
			replaceInFile(t, recordPath("feature-a/stories/S001.md"), "status: pending\n", "status: pending\npriority: lowest\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			checkout, root, _ := onANewHostWith(t, func(*standin.Call) standin.Then { return standin.GoOn })
			mustRun(t, checkout, "edit", "settings", "--program", "pre-commit="+preCommitOf(t))
			// It also tells of xp setup, because the hooks were not accepted yet.
			runXP(t, checkout, "create", "project", "feature-a")
			mustRun(t, checkout, "create", "iteration", "First")
			mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It works.", "Story one")
			gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "5\nxp 0.9.0\n")
			gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--all", "--message", "an earlier model")
			mustRun(t, checkout, "setup", "--accept-hooks")

			raise(t, checkout)

			mustRun(t, checkout, "edit", "--title", "Changed", "1")
			if model := gittest.Git(t, root, "show", "HEAD:"+records.ModelFile); !strings.HasPrefix(model, "6\n") {
				t.Fatalf("the model of the records is %q, want 6", model)
			}
			mustRun(t, checkout, "edit", "--title", "Changed again", "1")
		})
	}
}

func TestRecordsOfALaterModelAreReadWithAWarningAndEveryCommandThatWritesIsRefused(t *testing.T) {
	checkout, root := withLaterModel(t)
	later := "xp: the records in " + root + " are of model 7, and this xp writes only up to model 6, so it only reads them; " +
		"to change them, install xp 0.10.0 or a later release\n"

	backlog, warned, status := runXP(t, checkout, "backlog")
	_, refused, refusedStatus := runXP(t, checkout, "status", "1", "in_progress")

	if !strings.Contains(backlog, "Story one") || warned != later || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want the backlog, %q and 0", backlog, warned, status, later)
	}
	if !strings.HasPrefix(refused, "xp status: the records in "+root+" are of model 7") || !strings.Contains(refused, "install xp 0.10.0") || refusedStatus != 1 {
		t.Errorf("xp status: error output %q, exit status %d; want the refusal and 1", refused, refusedStatus)
	}
}

func TestTheRefusalOfAWriteIsTheWarningOfTheModel(t *testing.T) {
	checkout, root := withLaterModel(t)

	_, refused, status := runXP(t, checkout, "status", "1", "in_progress")
	_, warned, _ := runXP(t, checkout, "backlog")

	if strings.Count(refused, "are of model 7") != 1 || warned != "" || status != 1 {
		t.Errorf("xp status: error output %q, exit status %d, then xp backlog: %q; want the refusal once, 1, and nothing more", refused, status, warned)
	}
	_ = root
}

func TestSetupOnRecordsOfALaterModelSaysItOnceAndWritesNothing(t *testing.T) {
	checkout, root := withLaterModel(t)
	gittest.Git(t, root, "clean", "--quiet", "-fx", "--", ".pre-commit-config.yaml", ".markdownlint.yaml")

	_, refused, status := runXP(t, checkout, "setup")

	if strings.Count(refused, "are of model 7") != 1 || status != 1 {
		t.Errorf("xp setup: error output %q, exit status %d; want the refusal once and 1", refused, status)
	}
	if left := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all"); left != "" {
		t.Errorf("git status = %q, want nothing written", left)
	}
}
