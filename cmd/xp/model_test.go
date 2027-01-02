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
	return withModel(t, "7\nxp 0.10.0\n")
}

func withModel(t *testing.T, model string) (checkout, root string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	root = filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), model)
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "another model")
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
			gittest.Git(t, root, "rm", "--quiet", records.ModelFile)
			gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "no model")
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

func TestRecordsOfAModelOfBeforeAreRefusedByEveryCommandThatReadsOrWritesThem(t *testing.T) {
	checkout, root := withModel(t, "5\nxp 0.23.0\n")
	passage := "the records in " + root + " are of model 5, which this xp does not read, so it changes nothing; " +
		"before this version is used, they pass to model 6 by the scripts of the release v0.27.0 of xp, in https://github.com/br-arruda/xp-mcp-server/tree/v0.27.0/scripts, as https://github.com/br-arruda/xp-mcp-server/blob/v0.27.0/README.md#records-of-before says\n"

	for _, args := range [][]string{{"backlog"}, {"check"}, {"show", "1"}, {"create", "iteration", "Second"}} {
		printed, refused, status := runXP(t, checkout, args...)

		if printed != "" || refused != "xp "+args[0]+": "+passage || status != 1 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want the refusal alone and 1", args, printed, refused, status)
		}
	}
	mustRun(t, checkout, "setup", "--only", "skill")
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
