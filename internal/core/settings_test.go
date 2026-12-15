package core_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAProjectWithNothingSetAnswersTheDefaultStorageWritingNothing(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, workspace core.Workspace, database string){
		"created now": func(t *testing.T, workspace core.Workspace, _ string) { createProject(t, workspace, "feature-a") },
		"written before settings existed": func(t *testing.T, _ core.Workspace, database string) {
			copyFile(t, databaseAt4bd4c88, database)
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			database := databaseOf(home, "feature-a")
			prepare(t, workspace, database)
			before := everyRecord(t, database)

			settings, err := workspace.ReadSettings("")
			if err != nil {
				t.Fatalf("ReadSettings() error = %v", err)
			}

			folder := filepath.Dir(database)
			want := []core.Destination{
				{Artifact: "project_document", Storage: "repository", Path: "docs/project.md", Resolved: "docs/project.md"},
				{Artifact: "decisions", Storage: "repository", Path: "docs/decisions/", Resolved: "docs/decisions/"},
				{Artifact: "contracts", Storage: "repository", Path: "docs/", Resolved: "docs/"},
				{Artifact: "spikes", Storage: "repository", Path: "spikes/", Resolved: "spikes/"},
				{Artifact: "item_texts", Storage: "local", Path: "iterations/", Resolved: filepath.Join(folder, "iterations")},
			}
			if settings.Project != "feature-a" || !reflect.DeepEqual(settings.Storage, want) || len(settings.Version) != 16 {
				t.Errorf("ReadSettings() = %+v, want the defaults %+v of project feature-a with a version", settings, want)
			}
			if after := everyRecord(t, database); !reflect.DeepEqual(after, before) {
				t.Errorf("the records after reading the settings are %v, want them untouched: %v", after, before)
			}
		})
	}
}
