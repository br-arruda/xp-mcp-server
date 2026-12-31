package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func modelHere(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repository(), records.ModelFile))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func lastCommitHas(t *testing.T, path string) bool {
	t.Helper()
	return strings.Contains(gittest.Git(t, repository(), "show", "--name-only", "--format=", "HEAD"), path)
}

func TestTheFirstWriteRaisesTheRecordsToTheModelOfThisXPInItsCommit(t *testing.T) {
	core.SetRelease("0.9.0")
	t.Cleanup(func() { core.SetRelease("") })
	workspace := newWorkspace(t)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	if got := modelHere(t); got != "6\nxp 0.9.0\n" || !lastCommitHas(t, records.ModelFile) {
		t.Errorf("the model = %q, want 6 from the first write, in its commit", got)
	}
}

func TestRecordsOfALaterModelAreReadWithAWarningOnceAndNeverWritten(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	gittest.WriteFile(t, filepath.Join(repository(), records.ModelFile), "7\nxp 0.10.0\n")
	gittest.Git(t, repository(), "add", records.ModelFile)
	gittest.Git(t, repository(), "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	before := files(t)
	later := []string{"the records in " + repository() + " are of model 7", "writes only up to model 6", "install xp 0.10.0 or a later release"}

	readBacklog(t, workspace)
	notices := workspace.ModelNotices()
	_, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "- a"})
	readBacklog(t, workspace)

	checkRefused(t, "CreateStory()", err, later...)
	checkSameFiles(t, before)
	checkRefused(t, "ModelNotices()", errorsIn(notices), append(later, "so it only reads them")...)
	if len(notices) != 1 {
		t.Errorf("ModelNotices() = %q, want one", notices)
	}
	if again := workspace.ModelNotices(); len(again) != 0 {
		t.Errorf("ModelNotices() = %q the second time, want none", again)
	}
}

func TestRecordsOfAModelOfBeforeAreReadWithAWarningOnceAndNeverWritten(t *testing.T) {
	workspace := newProject(t)
	gittest.WriteFile(t, filepath.Join(repository(), "acme", "repo", "sample", "it01", "S001.md"), "# Story\n")
	gittest.WriteFile(t, filepath.Join(repository(), records.ModelFile), "5\nxp 0.23.0\n")
	gittest.Git(t, repository(), "add", "--all")
	gittest.Git(t, repository(), "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "of before")
	before := files(t)
	passage := []string{"the records in " + repository() + " are of model 5, which this xp does not read", "scripts/passage.nu"}

	backlog := readBacklog(t, workspace)
	notices := workspace.ModelNotices()
	_, err := workspace.CreateIteration(core.NewIteration{Title: "Second"})

	checkRefused(t, "CreateIteration()", err, passage...)
	checkSameFiles(t, before)
	checkRefused(t, "ModelNotices()", errorsIn(notices), passage...)
	if len(notices) != 1 || len(workspace.ModelNotices()) != 0 {
		t.Errorf("ModelNotices() = %q, want one, once", notices)
	}
	// An advice to move each file would lose what the script keeps.
	if len(backlog.Problems) != 0 {
		t.Errorf("Problems = %+v, want none", backlog.Problems)
	}
}

func errorsIn(notices []string) error {
	if len(notices) == 0 {
		return nil
	}
	return stringError(strings.Join(notices, "\n"))
}

type stringError string

func (s stringError) Error() string { return string(s) }
