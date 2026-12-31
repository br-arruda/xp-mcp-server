package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// ofTwoOrganizations answers a checkout of acme/repo, with the project shop of it and the project infra of acme/infra
// among the records of acme, and support among the ones of beta.
func ofTwoOrganizations(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	createProject(t, openWorkspace(t, checkout), "shop")
	createProject(t, openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/infra.git")), "infra")
	createProject(t, openWorkspace(t, gittest.NewCheckout(t, "https://example.com/beta/support.git")), "support")
	return checkout
}

func openOf(t *testing.T, folder, organization string) core.Workspace {
	t.Helper()
	workspace, err := core.OpenWorkspace(folder, organization)
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func everyLabel(t *testing.T, workspace core.Workspace) string {
	t.Helper()
	labels, err := workspace.Labels()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(labels, " ")
}

func TestTheOrganizationIsTheOneThatWasSaidClosestToTheCommand(t *testing.T) {
	checkout := ofTwoOrganizations(t)
	outside := t.TempDir()
	const ofAcme, ofBeta = "infra shop", "support"
	check := func(folder, given, want string) {
		t.Helper()
		if got := everyLabel(t, openOf(t, folder, given)); got != want {
			t.Errorf("the projects from %s with %q are %q, want %q", folder, given, got, want)
		}
	}

	check(checkout, "", ofAcme)
	check(checkout, "beta", ofBeta)
	t.Setenv("XP_ORGANIZATION", "beta")
	check(checkout, "", ofBeta)
	check(checkout, "acme", ofAcme)
	t.Setenv("XP_ORGANIZATION", "")
	configure(t, "default-organization = \"beta\"\n")
	check(checkout, "", ofAcme)
	check(outside, "", ofBeta)
	check(gittest.NewCheckout(t, ""), "", ofBeta)
}

func TestWithNothingThatSaysTheOrganizationTheOnlyOneOfTheMachineIsTakenAndNoOneIsGuessed(t *testing.T) {
	ofTwoOrganizations(t)
	outside := t.TempDir()
	file := configure(t, "")

	_, err := core.OpenWorkspace(outside, "")

	if _, is := errors.AsType[core.NoOrganization](err); !is {
		t.Errorf("OpenWorkspace() error = %v, want that there is no organization", err)
	}
	checkRefused(t, "OpenWorkspace()", err, `the argument "organization"`, "XP_ORGANIZATION", "origin", "default-organization in "+file, `"acme", "beta"`)

	if err := os.RemoveAll(filepath.Join(filepath.Dir(repository()), "beta")); err != nil {
		t.Fatal(err)
	}
	if got := everyLabel(t, openOf(t, outside, "")); got != "infra shop" {
		t.Errorf("the projects with the records of acme alone are %q, want the ones of acme", got)
	}
	if err := os.RemoveAll(repository()); err != nil {
		t.Fatal(err)
	}
	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(outside, "")), "the records of none")
}

func TestANameThatNoOrganizationCanHaveIsRefused(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	for _, name := range []string{"../acme", "/acme", "acme/", ".git", `acme\team`} {
		checkRefused(t, "OpenWorkspace("+name+")", errorOf(core.OpenWorkspace(checkout, name)), "is not the name of an organization")
	}
}

func TestAProjectOfAnotherRepositoryOfTheOrganizationIsUsedByItsNameAndNeverTakenWithoutIt(t *testing.T) {
	workspace := openWorkspace(t, ofTwoOrganizations(t))

	if backlog := readBacklog(t, workspace); backlog.Project != "shop" {
		t.Errorf("ReadBacklog() = %+v, want the only project of the repository", backlog)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "infra", Title: "First"}); err != nil || workspace.WroteIn() != "infra" {
		t.Errorf("CreateIteration(infra) wrote in %q, %v, want infra", workspace.WroteIn(), err)
	}
	checkRefused(t, "ReadBacklog(support)", errorOf(workspace.ReadBacklog("support")), `project "support" does not exist in the organization "acme"`, pathOf("support"))
	checkRefused(t, "CreateProject(infra)", errorOf(workspace.CreateProject(core.NewProject{Label: "infra"})), "example.com/acme/infra", "a label is of one project in its organization")
	if got := labels(t, workspace); got != "infra shop" {
		t.Errorf("ReadProjects() = %q, want the ones of the organization", got)
	}
}

func TestAFolderWithNoRepositoryTellsNoProjectAndListsTheOnesToName(t *testing.T) {
	ofTwoOrganizations(t)
	outside := openOf(t, t.TempDir(), "acme")

	err := errorOf(outside.ReadBacklog(""))

	if _, is := errors.AsType[core.NotChosen](err); !is {
		t.Errorf("ReadBacklog() error = %v, want that no project was chosen", err)
	}
	checkRefused(t, "ReadBacklog()", err, "is not inside a git repository", `the argument "project"`, `"infra", "shop"`)
	if backlog, err := outside.ReadBacklog("shop"); err != nil || backlog.Project != "shop" {
		t.Errorf("ReadBacklog(shop) = %+v, %v, want it by its name", backlog, err)
	}
	checkRefused(t, "CreateProject()", errorOf(outside.CreateProject(core.NewProject{Label: "new"})), "is not inside a git repository")
	checkRefused(t, "UseProject()", errorOf(outside.UseProject("shop")), "is not inside a git repository")
}

func TestTheDocumentsOfAProjectAreNotReadFromTheCheckoutOfAnotherRepository(t *testing.T) {
	checkout := ofTwoOrganizations(t)
	gittest.WriteFile(t, filepath.Join(checkout, "docs/project.md"), "# The shop\n")
	for _, folder := range []string{checkout, t.TempDir()} {
		found, err := openOf(t, folder, "acme").ReadDocuments("infra", "")

		if err != nil || len(found.Documents) != 0 || !slices.ContainsFunc(found.Missing, func(one string) bool {
			return strings.Contains(one, "docs/project.md is in the repository example.com/acme/infra")
		}) {
			t.Errorf("ReadDocuments(infra) = %+v, %v, want none, and the repository that has them", found, err)
		}
	}
}
