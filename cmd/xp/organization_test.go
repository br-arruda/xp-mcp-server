package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// checkoutOfTwoOrganizations answers a checkout of acme/sample, with the project feature-a of it and infra of acme/infra
// among the records of acme, each with a story, and support among the ones of beta.
func checkoutOfTwoOrganizations(t *testing.T) (checkout string) {
	t.Helper()
	home := gittest.IsolateFromTheUser(t)
	mustWrite(t, filepath.Join(home, ".config/xp/config.toml"), strings.Replace(gittest.Programs(t), "[hooks]\n", "[hooks]\n\"~/.local/share/xp/beta\" = false\n", 1))
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	projectWithAStory(t, gittest.NewCheckout(t, "https://example.com/acme/infra.git"), "infra")
	projectWithAStory(t, gittest.NewCheckout(t, "https://example.com/beta/support.git"), "support")
	return checkout
}

func TestEveryProjectIsTheOnesOfOneOrganizationWhateverTheirRepositories(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)

	checkRows(t, mustRun(t, checkout, "backlog", "-A"), "| PROJECT |", "| feature-a | 1 |", "| infra | 1 |")
	checkRows(t, mustRun(t, checkout, "backlog", "-A", "-o", "beta"), "| PROJECT |", "| support | 1 |")
	checkRows(t, mustRun(t, checkout, "search", "-A", "story"), "| PROJECT |", "| feature-a | 1 |", "| infra | 1 |")
	checkRows(t, mustRun(t, t.TempDir(), "search", "--organization", "beta", "-A", "story"), "| PROJECT |", "| support | 1 |")
	checkRows(t, mustRun(t, checkout, "list", "projects"), "| LABEL |", "| feature-a |", "| infra |")
}

func TestTheFlagSaysTheOrganizationOfACommandInAnyFolder(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)

	mustRun(t, checkout, "status", "-o", "beta", "-p", "support", "1", "in_progress")
	if printed := mustRun(t, t.TempDir(), "show", "--organization", "beta", "-p", "support", "1"); !strings.Contains(printed, "in_progress") {
		t.Errorf("xp show printed %q, want the story that was started", printed)
	}
	mustRun(t, checkout, "create", "project", "-o", "beta", "desk")
	if path := filepath.Join(gittest.Home(), ".local/share/xp/beta/projects/desk/project.md"); mustRead(t, path) != "---\nrepository: example.com/acme/sample\n---\n" {
		t.Errorf("%s = %q, want the repository of the checkout", path, mustRead(t, path))
	}
}

func TestTheRefusalForLackOfAnOrganizationNamesTheFlagAndTheOnesThatAreHere(t *testing.T) {
	checkoutOfTwoOrganizations(t)

	_, stderr, status := runXP(t, t.TempDir(), "backlog")

	if status != 1 || !strings.Contains(stderr, "give --organization, or set the variable XP_ORGANIZATION") || !strings.Contains(stderr, `"acme", "beta"`) {
		t.Errorf("xp backlog said %q (exit status %d), want the ways and the organizations", stderr, status)
	}
}

func TestTheOrganizationIsGivenOnce(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	for _, args := range [][]string{{"-o", "acme", "--organization", "beta"}, {"-o", ""}} {
		if _, stderr, status := runXP(t, t.TempDir(), append([]string{"backlog"}, args...)...); status != 2 || !strings.Contains(stderr, "organization") {
			t.Errorf("xp backlog %q said %q (exit status %d), want a refusal of the flag", args, stderr, status)
		}
	}
}
