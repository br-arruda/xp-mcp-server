package core_test

import (
	"encoding/json"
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

func TestAChangeSetsOneArtifactAndAnswersTheSettingsSayingNoFileMoved(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	read := readSettings(t, workspace)

	changed, err := workspace.ChangeSettings(core.SettingsChange{
		Artifact: "decisions", Storage: "local", Path: "records/decisions/", Version: read.Version,
	})
	if err != nil {
		t.Fatalf("ChangeSettings() error = %v", err)
	}

	again := readSettings(t, workspace)
	want := core.Destination{Artifact: "decisions", Storage: "local", Path: "records/decisions/",
		Resolved: filepath.Join(filepath.Dir(databaseOf(home, "feature-a")), "records", "decisions")}
	if again.Storage[1] != want || again.Version == read.Version {
		t.Errorf("ReadSettings() after the change = %+v, want decisions at %+v and a new version", again, want)
	}
	if !reflect.DeepEqual(again.Storage, changed.Storage) || changed.Version != again.Version {
		t.Errorf("ChangeSettings() = %+v, want the settings as read after it, %+v", changed, again)
	}
	if changed.Moved == "" || again.Moved != "" {
		t.Errorf("the answer of the change says %q and that of the read %q, want only the change to say no file was moved",
			changed.Moved, again.Moved)
	}
}

func TestAChangeFromAStaleVersionChangesNothingAndTheRefusalCarriesTheCurrentSettings(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	read := readSettings(t, workspace)
	if _, err := workspace.ChangeSettings(core.SettingsChange{
		Artifact: "spikes", Storage: "local", Path: "spikes/", Version: read.Version,
	}); err != nil {
		t.Fatal(err)
	}
	current := readSettings(t, workspace)

	_, err := workspace.ChangeSettings(core.SettingsChange{
		Artifact: "contracts", Storage: "local", Path: "contracts/", Version: read.Version,
	})

	answer, marshalErr := json.Marshal(current)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	want := `the settings of project "feature-a" changed since version ` + read.Version + ` was read, and nothing was changed; ` +
		"merge your change into the settings as they are now, below, and try again with their version:\n" + string(answer)
	if err == nil || err.Error() != want {
		t.Errorf("ChangeSettings() error = %v, want %q", err, want)
	}
	if after := readSettings(t, workspace); !reflect.DeepEqual(after, current) {
		t.Errorf("ReadSettings() after the refusal = %+v, want %+v", after, current)
	}
}

func readSettings(t *testing.T, workspace core.Workspace) core.Settings {
	t.Helper()
	settings, err := workspace.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	return settings
}
