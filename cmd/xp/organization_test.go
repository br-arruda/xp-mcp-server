package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func checkoutOfTwoOrganizations(t *testing.T) (checkout string) {
	t.Helper()
	home := gittest.IsolateFromTheUser(t)
	mustWrite(t, filepath.Join(home, ".config/xp/config.toml"), strings.Replace(gittest.Programs(t), "[hooks]\n", "[hooks]\n\"~/.local/share/xp/beta\" = false\n", 1))
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "use", "--clear")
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
}

func TestAProjectIsNotCreatedInTheCheckoutOfAnotherOrganization(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)

	_, stderr, status := runXP(t, checkout, "create", "project", "-o", "beta", "desk")

	if status != 1 || !strings.Contains(stderr, `this checkout is of the organization "acme", and not of "beta"`) || !strings.Contains(stderr, `give --organization with "acme"`) {
		t.Errorf("xp create project -o beta said %q (exit status %d), want that the checkout is of acme", stderr, status)
	}
	if _, err := os.Stat(filepath.Join(gittest.Home(), ".local/share/xp/beta/projects/desk")); !os.IsNotExist(err) {
		t.Errorf("the project is there: %v", err)
	}
}

func TestTheRefusalForLackOfAnOrganizationNamesTheFlagAndTheOnesThatAreHere(t *testing.T) {
	checkoutOfTwoOrganizations(t)

	_, stderr, status := runXP(t, t.TempDir(), "backlog")

	if status != 1 || !strings.Contains(stderr, "give --organization, or set the variable XP_ORGANIZATION") || !strings.Contains(stderr, `"acme", "beta"`) {
		t.Errorf("xp backlog said %q (exit status %d), want the ways and the organizations", stderr, status)
	}
}

func TestTheRefusalForLackOfAProjectSaysWhatTheCommandTakes(t *testing.T) {
	checkout := checkoutOfTwoOrganizations(t)
	withoutOrigin, withoutProject := gittest.NewCheckout(t, ""), gittest.NewCheckout(t, "https://example.com/acme/empty.git")
	check := func(folder, want string, args ...string) {
		t.Helper()
		_, stderr, status := runXP(t, folder, args...)
		if status != 1 || !strings.Contains(stderr, "; "+want) || strings.Contains(stderr, `the argument "project"`) {
			t.Errorf("xp %q said %q (exit status %d), want %q", args, stderr, status, want)
		}
	}
	const ofAcme, ofBeta = `, with one of "feature-a", "infra", or create one`, `, with one of "support", or set the one of this folder with xp use <project>, or create one`
	const orUse = `, with one of "feature-a", "infra", or set the one of this folder with xp use <project>, or create one`

	check(withoutOrigin, "give --project"+ofAcme, "backlog", "-o", "acme")
	check(checkout, "give --project"+ofBeta, "create", "story", "-o", "beta", "Lost")
	check(withoutProject, "give --project"+orUse, "backlog")
	check(withoutProject, "run xp use <project>"+ofAcme, "use")
	t.Setenv("XP_PROJECT", "gone")
	check(withoutProject, "give --project to each command"+ofAcme, "use")
	check(checkout, `give --project to each command, with one of "feature-a"`, "use")
	t.Setenv("XP_PROJECT", "")

	if err := os.RemoveAll(filepath.Join(gittest.Home(), ".local/share/xp/beta")); err != nil {
		t.Fatal(err)
	}
	check(t.TempDir(), "give --project"+ofAcme, "backlog")
	check(t.TempDir(), "give --project to each command"+ofAcme, "use")
}

func TestTheOrganizationIsGivenOnce(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	for _, args := range [][]string{{"-o", "acme", "--organization", "beta"}, {"-o", ""}} {
		if _, stderr, status := runXP(t, t.TempDir(), append([]string{"backlog"}, args...)...); status != 2 || !strings.Contains(stderr, "organization") {
			t.Errorf("xp backlog %q said %q (exit status %d), want a refusal of the flag", args, stderr, status)
		}
	}
}
