package core_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var withNoRepository = core.NewProject{Label: "notes", NoRepository: true}

// inNoRepository answers a folder in no git repository, with the project notes, which was created there.
func inNoRepository(t *testing.T) (folder string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	folder = t.TempDir()
	if _, err := openOf(t, folder, "acme").CreateProject(withNoRepository); err != nil {
		t.Fatal(err)
	}
	return folder
}

func checkUsed(t *testing.T, folder, want string) {
	t.Helper()
	used, err := openOf(t, folder, "").ReadUsedProject()
	if err != nil || used.Project != want || used.From != core.FromFolder {
		t.Errorf("ReadUsedProject() in %s = %+v, %v, want %s, by the default of the folder", folder, used, err, want)
	}
}

func TestAProjectWithNoRepositoryIsCreatedOnlyOnceItIsConfirmed(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	folder := t.TempDir()
	file := configure(t, "")
	unconfirmed := core.NewProject{Label: "notes"}
	refused := func(err error) {
		t.Helper()
		checkRefused(t, "the creation", err, "is not inside a git repository", `the argument "no_repository"`, "create-without-repository = true in "+file, "git init")
	}

	refused(core.RefuseNewProject(folder, "acme", unconfirmed))
	refused(errorOf(openOf(t, folder, "acme").CreateProject(unconfirmed)))
	if err := core.RefuseNewProject(folder, "acme", withNoRepository); err != nil {
		t.Errorf("RefuseNewProject() of who confirmed = %v, want it taken", err)
	}
	configure(t, "create-without-repository = true\n")
	if err := core.RefuseNewProject(folder, "acme", unconfirmed); err != nil {
		t.Errorf("RefuseNewProject() with the key = %v, want it taken", err)
	}
	createProject(t, openOf(t, folder, "acme"), "notes")
	checkUsed(t, folder, "notes")
}

func TestInsideAGitRepositoryOnlyWhoAsksHasTheDocumentsAmongTheRecords(t *testing.T) {
	for name, origin := range map[string]string{"with an origin": origin, "with no origin": ""} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			configure(t, "create-without-repository = true\n")
			checkout := gittest.NewCheckout(t, origin)
			createProject(t, openOf(t, checkout, "acme"), "web")
			if settings := files(t)["projects/web/project.md"]; strings.Contains(settings, "local") {
				t.Errorf("project.md with the key alone = %q, want the documents in the repository", settings)
			}

			if err := core.RefuseNewProject(checkout, "acme", withNoRepository); err != nil {
				t.Errorf("RefuseNewProject() = %v, want it taken", err)
			}
			if _, err := openOf(t, checkout, "acme").CreateProject(withNoRepository); err != nil {
				t.Fatal(err)
			}

			if settings := files(t)["projects/notes/project.md"]; strings.Contains(settings, "repository") || strings.Count(settings, "storage: local") != 3 {
				t.Errorf("project.md = %q, want the three documents among the records and no repository", settings)
			}
			checkUsed(t, checkout, "notes")
			writeIn(t, pathOf("notes"), "docs/project.md", "# Notes\n")
			writeIn(t, checkout, "docs/project.md", "# Web\n")
			if read := readDocuments(t, openWorkspace(t, checkout), "project"); len(read.Documents) != 1 || read.Documents[0].Title != "Notes" || read.Folder != pathOf("notes") || read.Branch != "none, among the records" {
				t.Errorf("ReadDocuments(project) = %+v, want the one among the records, and no checkout", read)
			}
		})
	}
}

func TestTheDocumentsOfAProjectWithNoRepositoryLiveAmongTheRecords(t *testing.T) {
	folder := inNoRepository(t)
	workspace := openWorkspace(t, folder)
	for file, text := range map[string]string{"docs/project.md": "# Notes\n", "docs/contract.md": "# Contract\n", "docs/decisions/ADR-001-mail.md": "# Mail\n"} {
		writeIn(t, pathOf("notes"), file, text)
	}

	for _, place := range readSettings(t, workspace).Storage {
		if place.Storage != "local" || !strings.HasPrefix(place.Resolved, pathOf("notes")) {
			t.Errorf("the place is %+v, want one among the records", place)
		}
	}
	if read := readDocuments(t, workspace, ""); len(read.Documents) != 3 || len(read.Missing) != 0 || read.Folder != pathOf("notes") {
		t.Errorf("ReadDocuments() = %+v, want the three in the folder of the project", read)
	}
	if folders := workspace.FoldersOfDecisions(); !slices.Equal(folders, []string{pathOf("notes/docs/decisions")}) {
		t.Errorf("FoldersOfDecisions() = %q, want the one among the records", folders)
	}
	if folders := openOf(t, t.TempDir(), "acme").FoldersOfDecisions(); len(folders) != 0 {
		t.Errorf("FoldersOfDecisions() of a folder with no default = %q, want none", folders)
	}
	if read, err := openOf(t, gittest.NewCheckout(t, origin), "acme").ReadDocuments("notes", "contract"); err != nil || len(read.Documents) != 1 {
		t.Errorf("ReadDocuments(contract) from a checkout of another = %+v, %v, want the one among the records", read, err)
	}
	if backlog := readBacklog(t, workspace); len(backlog.Problems) != 0 {
		t.Errorf("the problems are %q, want none", backlog.Problems)
	}
}

func TestAProjectWithNoRepositoryIsOfTheOrganizationThatTheMachineTells(t *testing.T) {
	ofTwoOrganizations(t)
	folder := t.TempDir()

	checkRefused(t, "RefuseNewProject()", core.RefuseNewProject(folder, "", withNoRepository), "nothing else says the organization", `"acme", "beta"`)
	configure(t, "default-organization = \"beta\"\n")
	if _, err := openOf(t, folder, "").CreateProject(withNoRepository); err != nil {
		t.Fatal(err)
	}
	configure(t, "")
	if got := everyLabel(t, openOf(t, folder, "")); got != "notes support" {
		t.Errorf("the projects are %q, want the ones of beta, which the default of the folder keeps", got)
	}
}

func TestAFolderInNoRepositoryHasADefaultOfItsOwn(t *testing.T) {
	first := inNoRepository(t)
	inside, other := filepath.Join(first, "inside"), t.TempDir()
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	const none = "so it tells no project"
	for _, folder := range []string{inside, other} {
		checkRefused(t, "ReadBacklog()", errorOf(openOf(t, folder, "").ReadBacklog("")), none)
	}

	if _, err := openOf(t, other, "").UseProject("notes"); err != nil {
		t.Fatal(err)
	}
	checkUsed(t, other, "notes")
	cleared, had, err := core.ClearDefault(first)
	if err != nil || !had || cleared.Folder == "" {
		t.Errorf("ClearDefault() = %+v, %v, %v, want the default taken away", cleared, had, err)
	}
	checkRefused(t, "ReadBacklog()", errorOf(openOf(t, first, "").ReadBacklog("")), none)
	checkUsed(t, other, "notes")
}

func TestTheDefaultOfAFolderIsNotOfTheRepositoryThatComesToBeThere(t *testing.T) {
	folder := inNoRepository(t)
	gittest.Git(t, folder, "init", "--quiet")

	checkRefused(t, "ReadBacklog()", errorOf(openWorkspace(t, folder).ReadBacklog("")), "was not set for the checkout that is there now", "run xp use <project>")
	if _, err := openWorkspace(t, folder).UseProject("notes"); err != nil {
		t.Fatal(err)
	}
	checkUsed(t, folder, "notes")

	if err := os.RemoveAll(filepath.Join(folder, ".git")); err != nil {
		t.Fatal(err)
	}
	checkRefused(t, "ReadBacklog()", errorOf(openWorkspace(t, folder).ReadBacklog("")), "was set for a checkout that is not there any more", "run xp use <project>")
}

func TestWhereNothingElseTellsTheOrganizationTheRefusalSaysWhatTheDefaultWas(t *testing.T) {
	ofTwoOrganizations(t)
	folder := t.TempDir()
	if _, err := openOf(t, folder, "acme").CreateProject(withNoRepository); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, folder, "init", "--quiet")

	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(folder, "")), `"notes" of the organization "acme", was not set for the checkout`, "nothing else says the organization")

	if _, had, err := core.ClearDefault(folder); err != nil || !had {
		t.Errorf("ClearDefault() = %v, %v, want the default that the refusal speaks of taken away", had, err)
	}
	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(folder, "")), `has no remote named "origin", and nothing else says the organization`)
}

func TestAProjectWithNoRepositoryIsCreatedAlsoInTheCheckoutOfAnotherOrganization(t *testing.T) {
	checkout := ofTwoOrganizations(t)
	checkRefused(t, "CreateProject()", errorOf(openOf(t, checkout, "beta").CreateProject(core.NewProject{Label: "notes"})), `this checkout is of the organization "acme", and not of "beta"`)

	if err := core.RefuseNewProject(checkout, "beta", withNoRepository); err != nil {
		t.Errorf("RefuseNewProject() = %v, want it taken", err)
	}
	if _, err := openOf(t, checkout, "beta").CreateProject(withNoRepository); err != nil {
		t.Fatal(err)
	}

	checkUsed(t, checkout, "notes")
	if settings := readSettings(t, openOf(t, checkout, "")); settings.Project != "notes" {
		t.Errorf("the settings with nothing named are of %q, want the default of the folder before the origin", settings.Project)
	}
}

func TestALabelIsTakenAgainOnlyInTheFolderWhoseDefaultItIs(t *testing.T) {
	folder := inNoRepository(t)

	if _, err := openWorkspace(t, folder).CreateProject(withNoRepository); err != nil {
		t.Errorf("CreateProject() again in the same folder: %v", err)
	}
	checkRefused(t, "CreateProject() in another folder", errorOf(openOf(t, t.TempDir(), "acme").CreateProject(withNoRepository)),
		`there is already a project "notes", of no repository; `, "run xp use notes if it is the one of this folder")
}

func TestAnItemThatStartsInNoRepositoryIsNotAskedForOne(t *testing.T) {
	workspace := openWorkspace(t, inNoRepository(t))
	createIteration(t, workspace, "First")
	createStory(t, workspace, "1", "a")

	started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})

	if len(started.Repositories) != 0 || started.Warning != "" || started.Holder != (records.Holder{}) {
		t.Errorf("started = %+v, want no repository, no worktree, no branch and no warning", started)
	}
}
