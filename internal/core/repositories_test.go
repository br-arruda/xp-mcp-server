package core_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const here, elsewhere = "example.com/acme/repo", "example.com/acme/infra"

// ofTwoProjects has the projects repo and infra, each of the repository of its name, and answers a checkout of the first
// that has no default.
func ofTwoProjects(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	createProject(t, openWorkspace(t, gittest.NewCheckout(t, origin)), "repo")
	createProject(t, openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/infra.git")), "infra")
	return gittest.NewCheckout(t, origin)
}

func TestTheRepositoriesOfAProjectAreTheOneOfItsSettingsAndTheOnesOfItsItemsButForTheDeleted(t *testing.T) {
	checkout := ofTwoProjects(t)
	const dates = "created_at: 2026-12-01T10:00:00.000Z\nupdated_at: 2026-12-01T10:00:00.000Z\n"
	inInfra := func(fields string) {
		t.Helper()
		writeByHand(t, "infra/stories/S001.md", "---\n"+fields+dates+"---\n# A\n")
	}
	inInfra("status: pending\n")
	if chosen := readBacklog(t, openWorkspace(t, checkout)).Project; chosen != "repo" {
		t.Errorf("the project is %q, want the only one that has the repository", chosen)
	}

	for status, more := range map[string]string{
		"pending": "", "done": "closed_at: 2026-12-02T10:00:00.000Z\n", "discarded": "closed_at: 2026-12-02T10:00:00.000Z\ndiscard_reason: No.\n",
	} {
		inInfra("status: " + status + "\n" + more + "repositories: [" + here + "]\n")
		err := errorOf(openWorkspace(t, checkout).ReadBacklog(""))
		checkRefused(t, "ReadBacklog() with an item that is "+status, err, "there is more than one project in this repository", `"infra", "repo"`, "xp use <project>")
	}

	inInfra("status: deleted\nstatus_before_deletion: done\ndeleted_at: 2026-12-02T10:00:00.000Z\nrepositories: [" + here + "]\n")
	if chosen := readBacklog(t, openWorkspace(t, checkout)).Project; chosen != "repo" {
		t.Errorf("the project is %q, want the one of the deleted item left out", chosen)
	}
}

func TestAProjectWhoseSettingsNameNoRepositoryIsOfTheOnesOfItsItemsAlone(t *testing.T) {
	checkout := ofTwoProjects(t)
	replaceByHand(t, "repo/project.md", "repository: "+here+"\n", "")

	err := errorOf(openWorkspace(t, checkout).ReadBacklog(""))

	checkRefused(t, "ReadBacklog()", err, "there is no project of this repository", `with one of "infra", "repo", or set the one of this folder with xp use <project>, or create one`)
	checkRefused(t, "CreateProject(repo)", errorOf(openWorkspace(t, checkout).CreateProject(core.NewProject{Label: "repo"})),
		`there is already a project "repo", of no repository, and not of `+here)
	writeByHand(t, "repo/bugs/B001.md", "---\nstatus: pending\nrepositories: ["+here+"]\ncreated_at: 2026-12-01T10:00:00.000Z\nupdated_at: 2026-12-01T10:00:00.000Z\n---\n# A\n")
	if chosen := readBacklog(t, openWorkspace(t, checkout)).Project; chosen != "repo" {
		t.Errorf("the project is %q, want the one whose item names the repository", chosen)
	}
}

func TestToStartAnItemAddsTheRepositoryWhereTheWorkStarts(t *testing.T) {
	for name, c := range map[string]struct {
		change core.StatusChange
		held   string
		want   []string
		warns  bool
	}{
		"in the checkout":                      {change: core.StatusChange{}, want: []string{here}},
		"in one that the item has":             {change: core.StatusChange{}, held: here, want: []string{here}},
		"with others in the item":              {change: core.StatusChange{}, held: elsewhere, want: []string{elsewhere, here}},
		"in a worktree by its name":            {change: core.StatusChange{Holder: records.Holder{Worktree: "feature-a"}}, want: []string{here}},
		"in a worktree by its path":            {change: core.StatusChange{Holder: records.Holder{Worktree: "../worktrees/feature-a"}}, want: []string{here}},
		"in a worktree that git does not know": {change: core.StatusChange{Holder: records.Holder{Worktree: "../infra.worktrees/feature-a"}}, held: elsewhere, want: []string{elsewhere}, warns: true},
		"in the one that the call says":        {change: core.StatusChange{Holder: records.Holder{Worktree: "feature-b"}, Repository: elsewhere}, want: []string{elsewhere}},
		"where the command runs":               {change: core.StatusChange{Holder: records.Holder{Worktree: "feature-b"}, IsWhereTheWorkIs: true}, want: []string{here}},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			gittest.Git(t, checkout, "worktree", "add", "--quiet", "--orphan", "-b", "feature-a", filepath.Join(filepath.Dir(checkout), "worktrees", "feature-a"))
			workspace := openWorkspace(t, checkout)
			createProject(t, workspace, "sample")
			createIteration(t, workspace, "First")
			createStory(t, workspace, "1", "a")
			if c.held != "" {
				replaceByHand(t, "sample/stories/S001.md", "status: pending\n", "status: pending\nrepositories: ["+c.held+"]\n")
			}
			c.change.Number, c.change.Status = "1", "in_progress"

			started := changeStatus(t, workspace, c.change)

			if !slices.Equal(started.Repositories, c.want) || !slices.Equal(readItem(t, workspace, "1").Repositories, c.want) {
				t.Errorf("the repositories are %v, want %v", started.Repositories, c.want)
			}
			if warns := strings.Contains(started.Warning, "does not say the repository where the work starts"); warns != c.warns {
				t.Errorf("the warning is %q, want one of the repository: %t", started.Warning, c.warns)
			}
		})
	}
}

func TestARepositoryIsGivenOnlyToAStartAndWithItsHost(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	for want, change := range map[string]core.StatusChange{
		`the argument "repository" applies only to the change to in_progress`: {Status: "discarded", Reason: "No.", Repository: here},
		`"acme/repo" in the field "repositories" is not a repository`:         {Status: "in_progress", Repository: "acme/repo"},
	} {
		change.Number, change.Version = "1", readItem(t, workspace, "1").Version
		checkRefused(t, fmt.Sprintf("ChangeItemStatus(%+v)", change), errorOf(workspace.ChangeItemStatus(change)), want)
	}
}

func TestTheDefaultOfAFolderKeepsItsOrganizationAndIsPassedOverByWhatNamesAnother(t *testing.T) {
	checkout := ofTwoOrganizations(t)
	createProject(t, openWorkspace(t, gittest.NewCheckout(t, "https://example.com/beta/shop.git")), "shop")
	if used, err := openOf(t, checkout, "beta").UseProject("shop"); err != nil || used.Organization != "beta" {
		t.Fatalf("UseProject(shop) = %+v, %v, want the one of beta", used, err)
	}
	check := func(given, organization, project string) {
		t.Helper()
		used, err := openOf(t, checkout, given).ReadUsedProject()
		if err != nil || used.Organization != organization || used.Project != project {
			t.Errorf("with %q the project is %q of %q (%v), want %q of %q", given, used.Project, used.Organization, err, project, organization)
		}
	}

	check("", "beta", "shop")
	check("beta", "beta", "shop")
	check("acme", "acme", "shop")
	t.Setenv("XP_ORGANIZATION", "acme")
	check("", "acme", "shop")
	check("beta", "beta", "shop")
	createProject(t, openOf(t, gittest.NewCheckout(t, origin), "acme"), "second")
	checkRefused(t, "ReadUsedProject()", errorOf(openOf(t, checkout, "").ReadUsedProject()), "there is more than one project in this repository", `"second", "shop"`)
}

func TestAProjectCreatedInACheckoutIsTheDefaultOfThatFolder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout, other := gittest.NewCheckout(t, origin), gittest.NewCheckout(t, origin)
	createProject(t, openWorkspace(t, checkout), "first")
	createProject(t, openWorkspace(t, checkout), "second")
	createProject(t, openWorkspace(t, other), "third")

	for folder, want := range map[string]string{checkout: "second", other: "third"} {
		if used, err := openWorkspace(t, folder).ReadUsedProject(); err != nil || used.Project != want || used.From != core.FromFolder {
			t.Errorf("ReadUsedProject() = %+v, %v, want %s as the default of the folder", used, err, want)
		}
	}
}

func TestAProjectOfAnotherOrganizationThanTheOneOfTheCheckoutIsNotCreated(t *testing.T) {
	checkout := ofTwoOrganizations(t)
	before := files(t)
	const says = `this checkout is of the organization "acme", and not of "beta", so nothing was created`

	checkRefused(t, "CreateProject(web)", errorOf(openOf(t, checkout, "beta").CreateProject(core.NewProject{Label: "web"})), says, `the argument "organization" with "acme"`)
	checkRefused(t, "RefuseNewProject(web)", core.RefuseNewProject(checkout, "beta", core.NewProject{Label: "web"}), says)
	if _, err := openOf(t, checkout, "beta").UseProject("support"); err != nil {
		t.Fatal(err)
	}
	checkRefused(t, "CreateProject(web)", errorOf(openWorkspace(t, checkout).CreateProject(core.NewProject{Label: "web"})), says)

	checkSameFiles(t, before)
	if err := core.RefuseNewProject(checkout, "acme", core.NewProject{Label: "web"}); err != nil {
		t.Errorf("RefuseNewProject(web) of acme = %v, want it taken", err)
	}
}
