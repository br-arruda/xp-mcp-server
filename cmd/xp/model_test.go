package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func withLaterModel(t *testing.T) (checkout, root string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	root = filepath.Join(os.Getenv("HOME"), ".local", "share", "xp")
	gittest.WriteFile(t, filepath.Join(root, records.ModelFile), "3\nxp 0.10.0\n")
	gittest.Git(t, root, "add", records.ModelFile)
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	return checkout, root
}

func TestRecordsOfALaterModelAreReadWithAWarningAndEveryCommandThatWritesIsRefused(t *testing.T) {
	checkout, root := withLaterModel(t)
	later := "xp: the records in " + root + " are of model 3, and this xp writes only up to model 2, so it only reads them; " +
		"to change them, install xp 0.10.0 or a later release\n"

	backlog, warned, status := runXP(t, checkout, "backlog")
	_, refused, refusedStatus := runXP(t, checkout, "status", "1", "in_progress")

	if !strings.Contains(backlog, "Story one") || warned != later || status != 0 {
		t.Errorf("xp backlog: printed %q, error output %q, exit status %d; want the backlog, %q and 0", backlog, warned, status, later)
	}
	if !strings.HasPrefix(refused, "xp status: the records in "+root+" are of model 3") || !strings.Contains(refused, "install xp 0.10.0") || refusedStatus != 1 {
		t.Errorf("xp status: error output %q, exit status %d; want the refusal and 1", refused, refusedStatus)
	}
}

func TestTheRefusalOfAWriteIsTheWarningOfTheModel(t *testing.T) {
	checkout, root := withLaterModel(t)

	_, refused, status := runXP(t, checkout, "status", "1", "in_progress")
	_, warned, _ := runXP(t, checkout, "backlog")

	if strings.Count(refused, "are of model 3") != 1 || warned != "" || status != 1 {
		t.Errorf("xp status: error output %q, exit status %d, then xp backlog: %q; want the refusal once, 1, and nothing more", refused, status, warned)
	}
	_ = root
}

func TestSetupOnRecordsOfALaterModelSaysItOnceAndWritesNothing(t *testing.T) {
	checkout, root := withLaterModel(t)
	gittest.Git(t, root, "clean", "--quiet", "-fx", "--", ".pre-commit-config.yaml", ".markdownlint.yaml")

	_, refused, status := runXP(t, checkout, "setup")

	if strings.Count(refused, "are of model 3") != 1 || status != 1 {
		t.Errorf("xp setup: error output %q, exit status %d; want the refusal once and 1", refused, status)
	}
	if left := gittest.Git(t, root, "status", "--porcelain", "--untracked-files=all"); left != "" {
		t.Errorf("git status = %q, want nothing written", left)
	}
}
