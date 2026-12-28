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

func TestTheFirstUseOfWhatCameAfterTheFirstModelRaisesTheRecordsInItsCommit(t *testing.T) {
	core.SetRelease("0.9.0")
	t.Cleanup(func() { core.SetRelease("") })
	for name, use := range map[string]func(t *testing.T, workspace core.Workspace){
		"insane": func(t *testing.T, workspace core.Workspace) {
			_, _ = changeFields(workspace, t, "1", map[string]any{"priority": "insane"})
		},
		"lowest": func(t *testing.T, workspace core.Workspace) {
			_, _ = changeFields(workspace, t, "1", map[string]any{"priority": "lowest"})
		},
		"a bug": func(t *testing.T, workspace core.Workspace) { createBug(t, workspace, core.NewItem{Iteration: "1"}) },
		"a tag": func(t *testing.T, workspace core.Workspace) {
			_, _ = changeFields(workspace, t, "1", map[string]any{"tags": []string{"cli"}})
		},
		"blocked": func(t *testing.T, workspace core.Workspace) { block(t, workspace, "1", machine) },
		"no worktrees": func(t *testing.T, workspace core.Workspace) {
			_, _ = workspace.ChangeSettings(core.SettingsChange{Worktrees: "none", Version: readSettings(t, workspace).Version})
		},
		"public records": func(t *testing.T, workspace core.Workspace) {
			_, _ = workspace.ChangeSettings(core.SettingsChange{Visibility: "public", Version: readSettings(t, workspace).Version})
		},
	} {
		t.Run(name, func(t *testing.T) {
			workspace := newProject(t)
			createStory(t, workspace, "1", "Story")
			if got := modelHere(t); got != "" {
				t.Fatalf("the model = %q before anything new is used, want no file", got)
			}

			use(t, workspace)

			want := "2\nxp 0.9.0\n"
			if name == "insane" || name == "lowest" || name == "no worktrees" {
				want = "3\nxp 0.9.0\n"
			}
			if name == "public records" {
				want = "4\nxp 0.9.0\n"
			}
			if got := modelHere(t); got != want || !lastCommitHas(t, records.ModelFile) {
				t.Errorf("the model = %q, in the last commit: %v; want %q in it", got, lastCommitHas(t, records.ModelFile), want)
			}
		})
	}
}

func TestRecordsThatAlreadyUseWhatCameAfterAreRaisedByTheFirstWriteOfThisXP(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	replaceByHand(t, "sample/it01/S001.md", "title: Story\n", "title: Story\ntags: [cli]\n")
	gittest.Git(t, repository(), "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--all", "--message", "by an xp that writes no model")

	createStory(t, workspace, "2", "Another")

	if got := modelHere(t); got != "2\n" || !lastCommitHas(t, "S002.md") || !lastCommitHas(t, records.ModelFile) {
		t.Errorf("the model = %q, want model 2 in the commit of the story", got)
	}
}

func TestRecordsOfALaterModelAreReadWithAWarningOnceAndNeverWritten(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	gittest.WriteFile(t, filepath.Join(repository(), records.ModelFile), "6\nxp 0.10.0\n")
	gittest.Git(t, repository(), "add", records.ModelFile)
	gittest.Git(t, repository(), "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "a later model")
	before := files(t)
	later := []string{"the records in " + repository() + " are of model 6", "writes only up to model 5", "install xp 0.10.0 or a later release"}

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

func errorsIn(notices []string) error {
	if len(notices) == 0 {
		return nil
	}
	return stringError(strings.Join(notices, "\n"))
}

type stringError string

func (s stringError) Error() string { return string(s) }
