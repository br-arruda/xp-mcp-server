package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestCreatingAProjectCreatesTheRepositoryUnderHomeAndItsFile(t *testing.T) {
	workspace := newWorkspace(t)

	project, err := workspace.CreateProject(core.NewProject{Label: "feature-a"})

	if want := (core.Project{Label: "feature-a", Path: pathOf("feature-a"), DefaultOf: project.DefaultOf}); err != nil || project != want {
		t.Errorf("CreateProject() = %+v, %v, want %+v", project, err, want)
	}
	want := map[string]string{"projects/feature-a/project.md": "---\nrepository: example.com/acme/repo\n---\n", "xp-model": "6\n"}
	checkSameFiles(t, want)
	if log := lastCommits(t, "9"); log != "feature-a: created\nThe .gitignore of the records: secrets and generated files stay out\n" {
		t.Errorf("log = %q, want the creation after the .gitignore", log)
	}
	if _, err := os.Stat(os.Getenv("XDG_DATA_HOME")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("XDG_DATA_HOME was used: %v", err)
	}
}

func TestCreatingTheSameProjectAgainReturnsTheSameOneAndWritesNothing(t *testing.T) {
	workspace := newWorkspace(t)
	first, _ := workspace.CreateProject(core.NewProject{Label: "feature-a"})
	log := lastCommits(t, "9")

	again, err := workspace.CreateProject(core.NewProject{Label: "feature-a"})

	if err != nil || again != first || lastCommits(t, "9") != log {
		t.Errorf("CreateProject() = %+v, %v, want %+v and no commit", again, err, first)
	}
}

func TestWithNoProjectTheRefusalSaysToCreateOneOnlyWhenNoOtherMachineMayHaveTheRecords(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "records.git")
	gittest.IsolateFromTheUser(t)
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	for name, c := range map[string]struct{ config, says string }{
		"no remote": {"", "if another machine has the records, bring them by naming their remote in <file>, as " +
			"https://github.com/br-arruda/xp-mcp-server#two-machines explains; otherwise create one"},
		"a remote that has none":          {"[organizations.acme]\nremote = " + strconv.Quote(remote) + "\n", "create one"},
		"a remote that cannot be reached": {"[organizations.acme]\nremote = " + strconv.Quote(remote+".away") + "\n", "create one only after what is on the remote is here"},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			file := configure(t, c.config)
			want := "there is no project of this repository in the records of the organization \"acme\", which are in " + pathOf("") + "; " + strings.Replace(c.says, "<file>", file, 1)

			if err := errorOf(openWorkspace(t, gittest.NewCheckout(t, origin)).ReadBacklog("")); err == nil || err.Error() != want {
				t.Errorf("ReadBacklog() error = %v, want %s", err, want)
			}
		})
	}
}

func TestWhatEarlierVersionsLeftIsNoProjectAndIsLeftAlone(t *testing.T) {
	workspace := newWorkspace(t)
	left := map[string]string{
		"projects/old/xp.db": "a database", "projects/old/iterations/3/66.md": "a text", "projects/sample/xp.db": "a database",
	}
	for path, content := range left {
		writeByHand(t, "../"+path, content)
	}
	if _, err := workspace.ReadBacklog(""); err == nil || !strings.Contains(err.Error(), "there is no project") {
		t.Errorf("ReadBacklog() error = %v, want that there is no project", err)
	}

	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")

	now := files(t)
	for path, content := range left {
		if now[path] != content {
			t.Errorf("%s = %q, want it as it was left", path, now[path])
		}
	}
	if tracked := gittest.Git(t, repository(), "ls-files"); tracked != ".gitignore\nprojects/sample/iterations/01.md\nprojects/sample/project.md\nxp-model\n" {
		t.Errorf("files of the repository = %q, want the records and the .gitignore alone", tracked)
	}
	checkRefused(t, "ReadBacklog() of a folder without its file", errorOf(workspace.ReadBacklog("old")), `project "old" does not exist`)
}

func TestALabelWithAccentsSpacesOrMarksNamesItsOwnFolder(t *testing.T) {
	workspace := newWorkspace(t)
	for _, label := range []string{"ação", "with space", "100%#[a]", "!(top)"} {
		createProject(t, workspace, label)
		if _, err := workspace.CreateIteration(core.NewIteration{Project: label, Title: "First"}); err != nil {
			t.Errorf("CreateIteration() in %q error = %v", label, err)
		}
		if _, err := os.Stat(pathOf(label + "/iterations/01.md")); err != nil {
			t.Error(err)
		}
	}
}

func TestALabelThatCannotNameAProjectCreatesNothing(t *testing.T) {
	workspace := newWorkspace(t)
	for label, says := range map[string]string{
		"": "it is empty", "a/b": "path separator", ".git": "starts with a dot", "settings": "is a word of the command line; a label cannot be any of: mcp, backlog",
		"deleted": "is a word of the command line", "findings": "is a word of the command line",
		":(top)": `it has ":", which Windows does not allow`, "100%?": `it has "?"`, "ends.": "ends with a dot", "ends ": "ends with a space",
		"con": "keeps for a device", "nul.md": "keeps for a device",
	} {
		checkRefused(t, "CreateProject("+label+")", errorOf(workspace.CreateProject(core.NewProject{Label: label})), says)
	}
	checkSameFiles(t, map[string]string{})
}

func TestALabelNearAWordOfTheCommandLineOrThatIsNoLongerOneIsAnOrdinaryLabel(t *testing.T) {
	workspace := newWorkspace(t)
	for _, label := range []string{"Settings", "settings-2", "itens", "install", "skill"} {
		createProject(t, workspace, label)
	}
}

func TestWithMoreThanOneProjectAndNoLabelTheyAreListedAndOneIsUsedByItsLabel(t *testing.T) {
	workspace := newWorkspace(t)
	createProject(t, workspace, "feature-b")
	createProject(t, workspace, "feature-a")

	checkRefused(t, "CreateIteration()", errorOf(workspace.CreateIteration(core.NewIteration{Title: "First"})), `"feature-a", "feature-b"`)
	checkRefused(t, "CreateIteration()", errorOf(workspace.CreateIteration(core.NewIteration{Project: "other", Title: "First"})), `project "other" does not exist`)
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-b", Title: "First"}); err != nil {
		t.Errorf("CreateIteration() in feature-b error = %v", err)
	}
	if _, inB := files(t)["projects/feature-b/iterations/01.md"]; !inB || len(files(t)) != 4 {
		t.Errorf("files = %v, want one iteration, in feature-b", files(t))
	}
}

func TestAProjectOfAnotherHostIsNeitherChosenNorReusedAndIsListedWithItsProblem(t *testing.T) {
	workspace := openWorkspace(t, underAnotherHost(t, "other.example"))
	const says = `project "feature-a" belongs to the repository example.com/acme/repo, not to other.example/acme/repo`

	if err := errorOf(workspace.ReadBacklog("feature-a")); err == nil || err.Error() != refusedUnder("other.example") {
		t.Errorf("ReadBacklog(feature-a) error = %v, want %s", err, refusedUnder("other.example"))
	}
	checkRefused(t, "CreateProject(feature-a)", errorOf(workspace.CreateProject(core.NewProject{Label: "feature-a", Separate: true})), `there is already a project "feature-a", of example.com/acme/repo, and not of other.example/acme/repo`)
	want := core.Projects{Projects: []core.ListedProject{{Label: "feature-a", Problems: []string{says}}}}
	if projects, err := workspace.ReadProjects(); err != nil || !reflect.DeepEqual(projects, want) {
		t.Errorf("ReadProjects() = %+v, %v, want %+v", projects, err, want)
	}
}

// underAnotherHost answers a checkout with no default whose origin has another host than the one that the project feature-a
// was created with.
func underAnotherHost(t *testing.T, host string) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	clearDefault(t, workspace)
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@"+host+":acme/repo.git")
	return checkout
}

func clearDefault(t *testing.T, workspace core.Workspace) {
	t.Helper()
	if _, _, err := workspace.ClearDefault(); err != nil {
		t.Fatal(err)
	}
}

func refusedUnder(host string) string {
	return `project "feature-a", in ` + pathOf("feature-a/project.md") + `, belongs to example.com/acme/repo, and the origin of this repository is ` + host + `/acme/repo. ` +
		`Ask the person whether they are one repository, as when a host is an SSH alias. If they are, give origin, with git remote set-url, an address with the host of the project, ` +
		`or keep it and correct the host where that project.md, or an item of the project, names the repository. If they are not, create a project with the argument "separate" and another label`
}

func TestRecordsUnderAnotherHostAreNamedInTheRefusalAndFoundInTheWaysThatItGives(t *testing.T) {
	for way, follow := range map[string]func(t *testing.T, checkout string){
		"the address of the project": func(t *testing.T, checkout string) {
			gittest.Git(t, checkout, "remote", "set-url", "origin", "git@example.com:acme/repo.git")
		},
		"the host corrected in the project": func(t *testing.T, _ string) {
			replaceByHand(t, "feature-a/project.md", "example.com", "work-alias")
		},
	} {
		t.Run(way, func(t *testing.T) {
			checkout := underAnotherHost(t, "work-alias")

			if err := errorOf(openWorkspace(t, checkout).ReadBacklog("")); err == nil || err.Error() != refusedUnder("work-alias") {
				t.Errorf("ReadBacklog() error = %v, want %s", err, refusedUnder("work-alias"))
			}

			follow(t, checkout)
			if backlog := readBacklog(t, openWorkspace(t, checkout)); backlog.Project != "feature-a" {
				t.Errorf("ReadBacklog() = %+v, want the one of feature-a", backlog)
			}
		})
	}
}

func TestAProjectBesideRecordsUnderAnotherHostIsCreatedOnlyAsOneOfASeparateRepository(t *testing.T) {
	checkout := underAnotherHost(t, "other.example")
	workspace := openWorkspace(t, checkout)
	before := files(t)
	for _, label := range []string{"feature-a", "feature-b"} {
		if err := errorOf(workspace.CreateProject(core.NewProject{Label: label})); err == nil || err.Error() != refusedUnder("other.example") {
			t.Errorf("CreateProject(%s) error = %v, want %s", label, err, refusedUnder("other.example"))
		}
	}
	checkSameFiles(t, before)

	if _, err := workspace.CreateProject(core.NewProject{Label: "feature-b", Separate: true}); err != nil {
		t.Errorf("CreateProject() of a separate repository error = %v", err)
	}

	if backlog := readBacklog(t, workspace); backlog.Project != "feature-b" {
		t.Errorf("ReadBacklog() = %+v, want the one of feature-b", backlog)
	}
	createProject(t, workspace, "feature-c")
	clearDefault(t, workspace)
	gittest.Git(t, checkout, "remote", "set-url", "origin", origin)
	if backlog := readBacklog(t, openWorkspace(t, checkout)); backlog.Project != "feature-a" {
		t.Errorf("ReadBacklog() from the first repository = %+v, want the one of feature-a", backlog)
	}
}

func TestAProjectUnderAnotherHostThatIsOnlyOnTheRemoteRefusesTheCreationToo(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "apart.git")
	gittest.IsolateFromTheUser(t)
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	checkout := gittest.NewCheckout(t, origin)
	onAHost := func() core.Workspace {
		home := t.TempDir()
		gittest.UseHome(t, home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		configure(t, "[organizations.acme]\nremote = "+strconv.Quote(remote)+"\n")
		return openWorkspace(t, checkout)
	}
	createProject(t, onAHost(), "apart")
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@work-alias:acme/repo.git")

	_, err := onAHost().CreateProject(core.NewProject{Label: "feature-b"})

	checkRefused(t, "CreateProject(feature-b)", err, `project "apart"`, "belongs to example.com/acme/repo")
	if _, isHere := files(t)["projects/feature-b/project.md"]; isHere {
		t.Error("the project was created")
	}
}

func TestWhatIsOnARemoteThatWasNotLookedAtComesBeforeTheRecordsUnderAnotherHost(t *testing.T) {
	checkout := underAnotherHost(t, "work-alias")
	configure(t, "[organizations.acme]\nremote = "+strconv.Quote(filepath.Join(t.TempDir(), "away.git"))+"\n")

	checkRefused(t, "ReadBacklog()", errorOf(openWorkspace(t, checkout).ReadBacklog("")), "create one only after what is on the remote is here")
}

func TestAProjectWhoseFileIsBrokenIsListedAndReadWithItsProblem(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Kept in sight")
	createProject(t, workspace, "other")
	writeByHand(t, "sample/project.md", "---\nrepository: "+here+"\nlanguage: user\n---\n")
	problem := pathOf("sample/project.md") + `:3: the field "language" needs its own fields below it`

	projects, err := workspace.ReadProjects()
	if err != nil || len(projects.Projects) != 2 || len(projects.Projects[0].Problems) != 0 || len(projects.Projects[1].Problems) != 1 ||
		!strings.HasPrefix(projects.Projects[1].Problems[0], problem) {
		t.Errorf("ReadProjects() = %+v, %v, want sample with the problem of its file", projects, err)
	}
	backlog, err := workspace.ReadBacklog("sample")
	if err != nil || len(backlog.Iterations) != 2 || len(backlog.Iterations[0].Items()) != 1 || len(backlog.Problems) != 1 {
		t.Errorf("ReadBacklog() = %+v, %v, want its records and the problem", backlog, err)
	}
	settings, err := workspace.ReadSettings("sample")
	if err != nil || len(settings.Problems) != 1 || len(settings.Storage) != 4 {
		t.Errorf("ReadSettings() = %+v, %v, want the defaults and the problem", settings, err)
	}
	checkRefused(t, "ChangeSettings()", errorOf(workspace.ChangeSettings(core.SettingsChange{
		Project: "sample", LanguageMode: "user", Version: settings.Version,
	})), "corrected by hand first", filepath.FromSlash("sample/project.md:3: "))
}

func TestWithoutHomeOrAnOpenedWorkspaceNothingIsWritten(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	t.Chdir(t.TempDir())
	var workspace core.Workspace
	for call, err := range map[string]error{
		"CreateProject": errorOf(workspace.CreateProject(core.NewProject{Label: "feature-a"})), "ReadProjects": errorOf(workspace.ReadProjects()),
		"CreateIteration": errorOf(workspace.CreateIteration(core.NewIteration{Title: "First"})),
	} {
		checkRefused(t, call, err, "not opened with OpenWorkspace")
	}
	checkout := gittest.NewCheckout(t, origin)
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(checkout, "")), "HOME is not set")
	for _, dir := range []string{home, "."} {
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Errorf("%s holds %v (%v), want nothing", dir, entries, err)
		}
	}
}

func TestWithoutGitTheErrorSaysToInstallIt(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	checkout := gittest.NewCheckout(t, origin)
	t.Setenv("PATH", filepath.Join(t.TempDir(), "none"))

	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(checkout, "")), "git is not installed")
}
