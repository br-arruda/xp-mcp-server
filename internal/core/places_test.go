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

func TestTheRecordsOfEachOrganizationAreARepositoryOfTheirOwnWithTheirRemote(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	remote := filepath.Join(t.TempDir(), "beta.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	configure(t, "[organizations.beta]\nremote = "+strconv.Quote(remote)+"\n")
	acme := openWorkspace(t, gittest.NewCheckout(t, origin))
	createProject(t, acme, "sample")
	before := files(t)
	beta := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/beta/repo.git"))
	folder := filepath.Join(home, ".local/share/xp/beta")

	project, err := beta.CreateProject(core.NewProject{Label: "sample"})
	if want := filepath.Join(folder, "projects/sample"); err != nil || project.Path != want {
		t.Errorf("CreateProject() = %+v, %v, want it in %s", project, err, want)
	}
	if got := createIteration(t, beta, "First"); !strings.HasPrefix(got.Path, project.Path) {
		t.Errorf("CreateIteration() = %+v, want it in %s", got, project.Path)
	}

	checkSameFiles(t, before)
	if log := gittest.Git(t, folder, "log", "--format=%s"); log != "sample it01: created\nsample: created\nThe .gitignore of the records: secrets and generated files stay out\n" {
		t.Errorf("log = %q, want every write of the organization", log)
	}
	if got := gittest.Git(t, folder, "remote", "get-url", "origin"); got != remote+"\n" {
		t.Errorf("origin = %q, want the configured one", got)
	}
	if got := gittest.Git(t, repository(), "remote"); got != "" {
		t.Errorf("remotes of the other organization = %q, want none", got)
	}
	if backlog := readBacklog(t, acme); len(backlog.Iterations) != 0 {
		t.Errorf("ReadBacklog() = %+v, want nothing of the other organization", backlog)
	}
}

func TestTheFolderForEveryProjectTakesThePlaceOfTheUsualOne(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	configure(t, "folder = \"~/records\"\n")

	project, err := openWorkspace(t, checkout).CreateProject(core.NewProject{Label: "sample"})

	if want := filepath.Join(home, "records/acme/projects/sample"); err != nil || project.Path != want {
		t.Errorf("CreateProject() = %+v, %v, want it in %s", project, err, want)
	}
	checkSameFiles(t, map[string]string{})
}

func TestWithABrokenConfigurationNothingIsOpenedNorCreated(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	path := configure(t, "folder = \"records\"\n")

	checkRefused(t, "OpenWorkspace()", errorOf(core.OpenWorkspace(checkout, "")), path+":1: ", "write its whole path")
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
	if err := os.Rename(filepath.Dir(repository()), filepath.Join(home, "records")); err != nil {
		t.Fatal(err)
	}
	configure(t, "folder = \"~/records\"\n")

	moved, err := openWorkspace(t, checkout).ReadSettings("")

	if want := filepath.Join(home, "records/acme/projects/sample"); err != nil || moved.Records != want || moved.Version != usual.Version {
		t.Errorf("ReadSettings() = %+v, %v, want the folder %s and the version %s", moved, err, want, usual.Version)
	}
}
