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
	root = filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "6\nxp 0.10.0\n")
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	return checkout, root
}

func TestTheHooksThatThePersonAcceptedStayAcceptedWhenTheModelOfTheRecordsIsRaised(t *testing.T) {
	byCommand := func(t *testing.T, checkout string) { mustRun(t, checkout, "edit", "--priority", "insane", "1") }
	byHand := func(t *testing.T, _ string) {
		story := recordPath("feature-a/it01/S001.md")
		mustWrite(t, story, strings.Replace(mustRead(t, story), "\ntitle: ", "\npriority: lowest\ntitle: ", 1))
	}
	for name, c := range map[string]struct {
		acceptedAt string
		raise      func(t *testing.T, checkout string)
	}{
		"accepted before the first, by a command": {"1", byCommand},
		"accepted before the first, by hand":      {"1", byHand},
		"accepted with the second, by a command":  {"2", byCommand},
		"accepted with the second, by hand":       {"2", byHand},
	} {
		t.Run(name, func(t *testing.T) {
			checkout, root, _ := onANewHostWith(t, func(*standin.Call) standin.Then { return standin.GoOn })
			accept := func(model string) {
				if c.acceptedAt == model {
					mustRun(t, checkout, "setup", "--accept-hooks")
				}
			}
			checkModel := func(want string) {
				t.Helper()
				if model := gittest.Git(t, root, "show", "HEAD:"+records.ModelFile); !strings.HasPrefix(model, want+"\n") {
					t.Fatalf("the model of the records is %q, want %s", model, want)
				}
			}
			mustRun(t, checkout, "edit", "settings", "--program", "pre-commit="+preCommitOf(t))
			accept("1")
			// It also tells of xp setup where the hooks were not accepted yet.
			runXP(t, checkout, "create", "project", "feature-a")
			mustRun(t, checkout, "create", "iteration", "First")
			mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It works.", "Story one")
			mustRun(t, checkout, "edit", "--tags", "cli", "1")
			checkModel("2")
			accept("2")

			c.raise(t, checkout)

			mustRun(t, checkout, "edit", "--title", "Changed", "1")
			checkModel("3")
			mustRun(t, checkout, "edit", "--title", "Changed again", "1")
		})
	}
}

func TestRecordsOfALaterModelAreReadWithAWarningAndEveryCommandThatWritesIsRefused(t *testing.T) {
	checkout, root := withLaterModel(t)
	later := "xp: the records in " + root + " are of model 6, and this xp writes only up to model 5, so it only reads them; " +
		"to change them, install xp 0.10.0 or a later release\n"

	backlog, warned, status := runXP(t, checkout, "backlog")
	_, refused, refusedStatus := runXP(t, checkout, "status", "1", "in_progress")

	if !strings.Contains(backlog, "Story one") || warned != later || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want the backlog, %q and 0", backlog, warned, status, later)
	}
	if !strings.HasPrefix(refused, "xp status: the records in "+root+" are of model 6") || !strings.Contains(refused, "install xp 0.10.0") || refusedStatus != 1 {
		t.Errorf("xp status: error output %q, exit status %d; want the refusal and 1", refused, refusedStatus)
	}
}

func TestTheRefusalOfAWriteIsTheWarningOfTheModel(t *testing.T) {
	checkout, root := withLaterModel(t)

	_, refused, status := runXP(t, checkout, "status", "1", "in_progress")
	_, warned, _ := runXP(t, checkout, "backlog")

	if strings.Count(refused, "are of model 6") != 1 || warned != "" || status != 1 {
		t.Errorf("xp status: error output %q, exit status %d, then xp backlog: %q; want the refusal once, 1, and nothing more", refused, status, warned)
	}
	_ = root
}

func TestSetupOnRecordsOfALaterModelSaysItOnceAndWritesNothing(t *testing.T) {
	checkout, root := withLaterModel(t)
	gittest.Git(t, root, "clean", "--quiet", "-fx", "--", ".pre-commit-config.yaml", ".markdownlint.yaml")

	_, refused, status := runXP(t, checkout, "setup")

	if strings.Count(refused, "are of model 6") != 1 || status != 1 {
		t.Errorf("xp setup: error output %q, exit status %d; want the refusal once and 1", refused, status)
	}
	if left := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all"); left != "" {
		t.Errorf("git status = %q, want nothing written", left)
	}
}
