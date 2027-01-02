package core_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// withNoOrigin answers a checkout that has no origin, with the project notes, which has one document there.
func withNoOrigin(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, "")
	createProject(t, openOf(t, checkout, "acme"), "notes")
	writeIn(t, checkout, "docs/project.md", "# Notes\n")
	return checkout
}

func checkDocumentsAreHere(t *testing.T, folder string) {
	t.Helper()
	workspace := openWorkspace(t, folder)
	if read := readDocuments(t, workspace, "project"); len(read.Documents) != 1 || read.Documents[0].Title != "Notes" {
		t.Errorf("ReadDocuments(project) = %+v, want the one of the checkout", read)
	}
	if folders := workspace.FoldersOfDecisions(); !slices.Equal(folders, []string{"docs/decisions/"}) {
		t.Errorf("FoldersOfDecisions() = %q, want the one of the project of the checkout", folders)
	}
}

func checkDocumentsAreNotHere(t *testing.T, workspace core.Workspace) {
	t.Helper()
	found, err := workspace.ReadDocuments("notes", "")
	if err != nil || len(found.Documents) != 0 || len(found.Missing) != 3 || !strings.Contains(found.Missing[0], "run xp use notes in the checkout that has it") {
		t.Errorf("ReadDocuments(notes) = %+v, %v, want none, and what to run", found, err)
	}
	if folders := workspace.FoldersOfDecisions(); len(folders) != 0 {
		t.Errorf("FoldersOfDecisions() = %q, want none", folders)
	}
}

func TestAProjectIsCreatedInACheckoutWithNoOriginAndIsItsDefault(t *testing.T) {
	checkout := withNoOrigin(t)

	if settings := files(t)["projects/notes/project.md"]; strings.Contains(settings, "repository") {
		t.Errorf("project.md = %q, want no repository", settings)
	}
	used, err := openWorkspace(t, checkout).ReadUsedProject()
	if err != nil || used.Organization != "acme" || used.Project != "notes" || used.From != core.FromFolder {
		t.Errorf("ReadUsedProject() = %+v, %v, want notes of acme, by the default of the folder", used, err)
	}
	checkDocumentsAreHere(t, checkout)
}

func TestInACheckoutWithNoOriginTheOrganizationIsTheOneThatTheMachineTells(t *testing.T) {
	ofTwoOrganizations(t)
	checkout := gittest.NewCheckout(t, "")
	const says = `has no remote named "origin", and nothing else says the organization`

	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(checkout, "")), says, `"acme", "beta"`)
	checkRefused(t, "RefuseNewProject(notes)", core.RefuseNewProject(checkout, "", "notes"), says)
	configure(t, "default-organization = \"beta\"\n")
	if err := core.RefuseNewProject(checkout, "", "notes"); err != nil {
		t.Errorf("RefuseNewProject(notes) = %v, want it taken, for beta", err)
	}
	createProject(t, openWorkspace(t, checkout), "notes")
	if got := everyLabel(t, openWorkspace(t, checkout)); got != "notes support" {
		t.Errorf("the projects are %q, want the ones of beta", got)
	}
}

func TestACheckoutWithNoOriginAndNoDefaultTellsNoProjectAndTakesOneByUse(t *testing.T) {
	ofTwoOrganizations(t)
	checkout := gittest.NewCheckout(t, "")

	checkRefused(t, "ReadBacklog()", errorOf(openOf(t, checkout, "acme").ReadBacklog("")),
		`has no remote named "origin", so it tells no project`, `with one of "infra", "shop"`+core.OrUse+", or create one")
	if _, err := openOf(t, checkout, "acme").UseProject("shop"); err != nil {
		t.Fatal(err)
	}
	if backlog := readBacklog(t, openWorkspace(t, checkout)); backlog.Project != "shop" {
		t.Errorf("ReadBacklog() = %+v, want the one of the default", backlog)
	}
}

func TestALabelThatIsTakenIsRefusedInACheckoutWithNoOriginUnlessItIsTheDefaultThere(t *testing.T) {
	checkout := withNoOrigin(t)
	createProject(t, openWorkspace(t, checkout), "notes")

	err := errorOf(openOf(t, gittest.NewCheckout(t, ""), "acme").CreateProject(core.NewProject{Label: "notes"}))

	checkRefused(t, "CreateProject(notes)", err, `there is already a project "notes", of no repository; `, "run xp use notes")
}

func TestInACheckoutWithNoNameTheDocumentsAreOfEveryProjectWithNoRepository(t *testing.T) {
	checkout := withNoOrigin(t)
	createProject(t, openOf(t, gittest.NewCheckout(t, origin), "acme"), "shop")
	createProject(t, openWorkspace(t, checkout), "second")
	workspace := openWorkspace(t, checkout)

	for _, label := range []string{"notes", "second"} {
		if read, err := workspace.ReadDocuments(label, "project"); err != nil || len(read.Documents) != 1 || read.Folder != workspaceFolder(t, workspace) {
			t.Errorf("ReadDocuments(%s) = %+v, %v, want the document of the checkout", label, read, err)
		}
	}
	if folders := workspace.FoldersOfDecisions(); !slices.Equal(folders, []string{"docs/decisions/", "docs/decisions/"}) {
		t.Errorf("FoldersOfDecisions() = %q, want the ones of the two projects", folders)
	}
	if found, err := workspace.ReadDocuments("shop", ""); err != nil || len(found.Documents) != 0 {
		t.Errorf("ReadDocuments(shop) = %+v, %v, want none, for it is of another repository", found, err)
	}
}

func workspaceFolder(t *testing.T, workspace core.Workspace) string {
	t.Helper()
	used, err := workspace.ReadUsedProject()
	if err != nil {
		t.Fatal(err)
	}
	return used.Folder
}

func TestInACheckoutWithANameTheDocumentsOfAProjectWithNoRepositoryAreOfTheDefaultOfTheFolder(t *testing.T) {
	withNoOrigin(t)
	other := gittest.NewCheckout(t, origin)
	writeIn(t, other, "docs/project.md", "# Notes\n")
	opened := openOf(t, other, "acme")
	checkDocumentsAreNotHere(t, opened)
	checkDocumentsAreNotHere(t, openOf(t, t.TempDir(), "acme"))

	if _, err := openOf(t, other, "acme").UseProject("notes"); err != nil {
		t.Fatal(err)
	}

	checkDocumentsAreHere(t, other)
	if read, err := opened.ReadDocuments("notes", "project"); err != nil || len(read.Documents) != 1 {
		t.Errorf("ReadDocuments() of who was open before xp use = %+v, %v, want the document", read, err)
	}
	createProject(t, openOf(t, gittest.NewCheckout(t, ""), "beta"), "notes")
	checkDocumentsAreNotHere(t, openOf(t, other, "beta"))
}

func TestAWorktreeOfARepositoryWithNoOriginHasADefaultOfItsOwn(t *testing.T) {
	checkout := withNoOrigin(t)
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)
	writeIn(t, worktree, "docs/project.md", "# Notes\n")

	checkRefused(t, "ReadUsedProject()", errorOf(openWorkspace(t, worktree).ReadUsedProject()), "so it tells no project")
	if _, err := openWorkspace(t, worktree).UseProject("notes"); err != nil {
		t.Fatal(err)
	}
	checkDocumentsAreHere(t, worktree)
}

func TestAnItemThatStartsWithNoOriginGetsNoRepositoryAndNoWarning(t *testing.T) {
	checkout := withNoOrigin(t)
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--orphan", "-b", "feature-a", filepath.Join(filepath.Dir(checkout), "worktrees", "feature-a"))
	workspace := openWorkspace(t, checkout)
	createIteration(t, workspace, "First")
	createStory(t, workspace, "1", "a")
	createStory(t, workspace, "1", "b")
	for number, worktree := range map[string]string{"1": "", "2": "../worktrees/feature-a"} {

		started := changeStatus(t, workspace, core.StatusChange{Number: number, Status: "in_progress", Holder: records.Holder{Worktree: worktree, Branch: "feature-a"}})

		if len(started.Repositories) != 0 || started.Warning != "" || started.Worktree != worktree || started.Branch != "feature-a" {
			t.Errorf("started = %+v, want the worktree %q and the branch, with no repository and no warning", started, worktree)
		}
	}
}

func TestAnOriginAddedLaterAsksForTheProjectAgainAndThenNamesTheRepositoryOfTheWork(t *testing.T) {
	checkout := withNoOrigin(t)
	createIteration(t, openWorkspace(t, checkout), "First")
	createStory(t, openWorkspace(t, checkout), "1", "a")
	gittest.Git(t, checkout, "remote", "add", "origin", origin)

	checkRefused(t, "ReadBacklog()", errorOf(openWorkspace(t, checkout).ReadBacklog("")),
		`"notes" of the organization "acme"`, "or its origin is another now", "run xp use <project>")
	if _, err := openWorkspace(t, checkout).UseProject("notes"); err != nil {
		t.Fatal(err)
	}

	checkDocumentsAreHere(t, checkout)
	started := changeStatus(t, openWorkspace(t, checkout), core.StatusChange{Number: "1", Status: "in_progress"})
	if !slices.Equal(started.Repositories, []string{here}) {
		t.Errorf("the repositories are %v, want the one of the origin", started.Repositories)
	}
}

func TestOutsideAGitRepositoryTheRefusalSaysThatOneIsEnough(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	outside := t.TempDir()
	const says = "a git repository is enough, with or without a remote"

	checkRefused(t, "RefuseNewProject()", core.RefuseNewProject(outside, "acme", "notes"), "is not inside a git repository", says)
	checkRefused(t, "CreateProject()", errorOf(openOf(t, outside, "acme").CreateProject(core.NewProject{Label: "notes"})), "is not inside a git repository", says)
	checkRefused(t, "UseProject()", errorOf(openOf(t, outside, "acme").UseProject("notes")), "is not inside a git repository", says)
}

func TestAnOriginThatIsAFolderOfTheMachineGivesTheCheckoutNoName(t *testing.T) {
	for name, address := range map[string]func(bare string) string{
		"a whole path":    func(bare string) string { return bare },
		"a relative path": func(string) string { return "../remote.git" },
		"a file URL":      func(bare string) string { return "file://" + filepath.ToSlash(bare) },
	} {
		t.Run(name, func(t *testing.T) {
			checkout := withNoOrigin(t)
			bare := filepath.Join(filepath.Dir(checkout), "remote.git")
			gittest.Git(t, "", "init", "--quiet", "--bare", bare)

			gittest.Git(t, checkout, "remote", "add", "origin", address(bare))

			if got, err := core.FindRepository(checkout); err != nil || got != (core.Repository{}) {
				t.Errorf("FindRepository() = %+v, %v, want one with no name", got, err)
			}
			checkDocumentsAreHere(t, checkout)
			clearDefault(t, openOf(t, checkout, "acme"))
			checkRefused(t, "ReadBacklog()", errorOf(openOf(t, checkout, "acme").ReadBacklog("")), `the remote "origin" of the git repository at `, "is a folder of this machine, so it tells no project")
			if _, err := openOf(t, checkout, "acme").UseProject("notes"); err != nil {
				t.Fatal(err)
			}
			checkDocumentsAreHere(t, checkout)
			createProject(t, openWorkspace(t, checkout), "second")
		})
	}
}

func TestAnyOtherOriginThatNamesNoRepositoryIsStillRefused(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	for _, address := range []string{"ftp://example.com/acme/sample.git", "https://example.com/sample.git", "git@example.com:sample.git"} {
		checkRefused(t, "FindRepository("+address+")", errorOf(core.FindRepository(gittest.NewCheckout(t, address))), "cannot name the repository")
	}
}

func TestTheDocumentsOfADefaultThatIsRefusedAreMissingForThatReason(t *testing.T) {
	checkout := withNoOrigin(t)
	gittest.Git(t, checkout, "remote", "add", "origin", origin)

	found, err := openWorkspace(t, checkout).ReadDocuments("notes", "")

	if err != nil || len(found.Missing) != 3 || !strings.Contains(found.Missing[0], "its origin is another now; run xp use <project>") || strings.Contains(found.Missing[0], "this is not one") {
		t.Errorf("ReadDocuments(notes) = %+v, %v, want none, and that the default of this folder is refused", found, err)
	}
}
