package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func configure(t *testing.T, content string) (path string) {
	t.Helper()
	path = filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xp", "config.toml")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
	return path
}

func labels(t *testing.T, workspace core.Workspace) string {
	t.Helper()
	projects, err := workspace.ReadProjects()
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, project := range projects.Projects {
		all = append(all, project.Label)
	}
	return strings.Join(all, " ")
}

func TestAProjectPointedAtAnotherRepositoryIsCreatedReadAndWrittenThereAndTheOthersStay(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	before := openWorkspace(t, checkout)
	createProject(t, before, "a-stays")
	createProject(t, before, "z-stays")
	usual := files(t)
	remote := filepath.Join(t.TempDir(), "team.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	configure(t, "[projects.\"acme/repo/moves\"]\nfolder = \"~/team\"\nremote = "+strconv.Quote(remote)+"\n")
	workspace := openWorkspace(t, checkout)
	team := filepath.Join(home, "team")

	project, err := workspace.CreateProject(core.NewProject{Label: "moves"})
	if want := filepath.Join(team, "acme/repo/moves"); err != nil || project.Path != want {
		t.Errorf("CreateProject() = %+v, %v, want it in %s", project, err, want)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "moves", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	story, err := workspace.CreateStory(core.NewItem{Project: "moves", Iteration: "1", Title: "a", AcceptanceCriteria: "- [x] It works."})
	if want := filepath.Join(team, "acme/repo/moves/stories/S001.md"); err != nil || story.Path != want {
		t.Errorf("CreateStory() = %+v, %v, want it in %s", story, err, want)
	}
	text, err := workspace.ReadText(core.ItemName{Project: "moves", Number: "1"})
	if err != nil || text.Path != story.Path {
		t.Errorf("ReadText() = %+v, %v, want the text of %s", text, err, story.Path)
	}

	checkSameFiles(t, usual)
	if got := labels(t, workspace); got != "a-stays moves z-stays" {
		t.Errorf("projects = %q, want the ones of the two repositories", got)
	}
	if log := gittest.Git(t, team, "log", "--format=%s"); log != "moves it01: S001 created\nmoves it01: created\nmoves: created\nThe .gitignore of the records: secrets and generated files stay out\n" {
		t.Errorf("log = %q, want every write of the project", log)
	}
	if got := gittest.Git(t, team, "remote", "get-url", "origin"); got != remote+"\n" {
		t.Errorf("origin = %q, want the configured one", got)
	}
	if got := gittest.Git(t, repository(), "remote"); got != "" {
		t.Errorf("remotes of the usual repository = %q, want none", got)
	}
	checkRefused(t, "ReadBacklog()", errorOf(workspace.ReadBacklog("")), `"a-stays", "moves", "z-stays"`)
	if _, err := workspace.ReadBacklog("a-stays"); err != nil {
		t.Errorf("ReadBacklog() of a project that stays error = %v", err)
	}
}

func TestAProjectIsOnlyWhereTheConfigurationSaysAndTheRefusalNamesTheFolder(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	createProject(t, openWorkspace(t, checkout), "moves")
	configure(t, "[projects.\"acme/repo/moves\"]\nfolder = \"~/team\"\n")
	workspace := openWorkspace(t, checkout)

	if got := labels(t, workspace); got != "" {
		t.Errorf("projects = %q, want none while the one that moves is not in its new place", got)
	}
	checkRefused(t, "ReadBacklog(moves)", errorOf(workspace.ReadBacklog("moves")),
		`project "moves" does not exist in this repository`, filepath.Join(home, "team/acme/repo/moves"))
	checkRefused(t, "ReadBacklog()", errorOf(workspace.ReadBacklog("")), pathOf(""), filepath.Join(home, "team/acme/repo"))
	if _, err := os.Stat(filepath.Join(home, "team")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a read created the folder: %v", err)
	}
}

func TestTheFolderForEveryProjectTakesThePlaceOfTheUsualOne(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	configure(t, "folder = \"~/records\"\n")

	project, err := openWorkspace(t, checkout).CreateProject(core.NewProject{Label: "sample"})

	if want := filepath.Join(home, "records/acme/repo/sample"); err != nil || project.Path != want {
		t.Errorf("CreateProject() = %+v, %v, want it in %s", project, err, want)
	}
	checkSameFiles(t, map[string]string{})
}

func TestWithABrokenConfigurationNothingIsOpenedNorCreated(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	path := configure(t, "folder = \"records\"\n")

	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(checkout)), path+":1: ", "write its whole path")
	if _, err := os.Stat(repository()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the usual folder: %v, want none", err)
	}
}

func TestTheSettingsSayTheFolderOfTheProjectWithoutAnotherVersion(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	usual, err := workspace.ReadSettings("")
	if err != nil || usual.Records != pathOf("sample") {
		t.Errorf("ReadSettings() = %+v, %v, want the folder %s", usual, err, pathOf("sample"))
	}
	if err := os.Rename(repository(), filepath.Join(home, "records")); err != nil {
		t.Fatal(err)
	}
	configure(t, "folder = \"~/records\"\n")

	moved, err := openWorkspace(t, checkout).ReadSettings("")

	if want := filepath.Join(home, "records/acme/repo/sample"); err != nil || moved.Records != want || moved.Version != usual.Version {
		t.Errorf("ReadSettings() = %+v, %v, want the folder %s and the version %s", moved, err, want, usual.Version)
	}
}
