package core_test

import (
	"encoding/json"
	"fmt"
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
			if settings.Language != (core.Language{Mode: "repository"}) {
				t.Errorf("ReadSettings() language = %+v, want the mode repository", settings.Language)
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

func TestAChangeSetsTheLanguageInEachModeAndTheVersionCoversIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	read := readSettings(t, workspace)

	for _, want := range []core.Language{{Mode: "fixed", Language: "Português do Brasil"}, {Mode: "user"}, {Mode: "repository"}} {
		changed, err := workspace.ChangeSettings(core.SettingsChange{
			LanguageMode: want.Mode, Language: want.Language, Version: read.Version,
		})
		if err != nil {
			t.Fatalf("ChangeSettings(%+v) error = %v", want, err)
		}

		again := readSettings(t, workspace)
		if again.Language != want || again.Version == read.Version || !reflect.DeepEqual(again.Storage, read.Storage) {
			t.Errorf("ReadSettings() after changing the language to %+v = %+v, want that language, a new version and the "+
				"storage untouched %+v", want, again, read.Storage)
		}
		if !reflect.DeepEqual(changed, again) {
			t.Errorf("ChangeSettings(%+v) = %+v, want the settings as read after it, %+v, saying nothing about files", want, changed, again)
		}
		read = again
	}
}

func TestAChangeFromAStaleVersionChangesNothingAndTheRefusalCarriesTheCurrentSettings(t *testing.T) {
	storage := core.SettingsChange{Artifact: "spikes", Storage: "local", Path: "spikes/"}
	language := core.SettingsChange{LanguageMode: "fixed", Language: "English"}
	for name, changes := range map[string][2]core.SettingsChange{
		"storage after storage":   {storage, {Artifact: "contracts", Storage: "local", Path: "contracts/"}},
		"language after storage":  {storage, language},
		"storage after language":  {language, storage},
		"language after language": {language, {LanguageMode: "user"}},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			createProject(t, workspace, "feature-a")
			read := readSettings(t, workspace)
			earlier, stale := changes[0], changes[1]
			earlier.Version, stale.Version = read.Version, read.Version
			if _, err := workspace.ChangeSettings(earlier); err != nil {
				t.Fatal(err)
			}
			current := readSettings(t, workspace)

			_, err := workspace.ChangeSettings(stale)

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
		})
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

func TestAChangeIsRefusedInWordsThatSayWhatIsAccepted(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	read := readSettings(t, workspace)
	outside := `the path %q leaves its root; give a path relative to the root of the repository, or to the folder of the ` +
		`project when the storage is local, that stays inside it`
	either := "give either an artifact with its storage and its path, or the language mode, with the language when the mode is fixed"

	for _, refused := range []struct {
		change core.SettingsChange
		want   string
	}{
		{core.SettingsChange{Artifact: "backlog", Storage: "local", Path: "backlog/"},
			`the artifact "backlog" is not one of project_document, decisions, contracts, spikes, item_texts`},
		{core.SettingsChange{Artifact: "decisions", Storage: "github", Path: "docs/"},
			`the storage "github" is neither repository nor local`},
		{core.SettingsChange{Artifact: "item_texts", Storage: "repository", Path: "docs/iterations/"},
			`the texts of the items are kept only in the local folder of the project, because the server never reads or ` +
				`writes files of the repository; give the storage local for item_texts`},
		{core.SettingsChange{Artifact: "decisions", Storage: "local", Path: ""},
			`the path of artifact "decisions" is empty; give a path relative to the root of the repository, or to the ` +
				`folder of the project when the storage is local`},
		{core.SettingsChange{Artifact: "decisions", Storage: "repository", Path: "/tmp/decisions/"},
			fmt.Sprintf(outside, "/tmp/decisions/")},
		{core.SettingsChange{Artifact: "item_texts", Storage: "local", Path: "../other/iterations/"},
			fmt.Sprintf(outside, "../other/iterations/")},
		{core.SettingsChange{}, either},
		{core.SettingsChange{Artifact: "decisions", Storage: "local", Path: "decisions/", LanguageMode: "user"},
			either + `, not both`},
		{core.SettingsChange{LanguageMode: "english"},
			`the language mode "english" is not one of repository, user, fixed`},
		{core.SettingsChange{Language: "English"},
			`the language mode "" is not one of repository, user, fixed`},
		{core.SettingsChange{LanguageMode: "fixed"},
			`the language mode fixed needs the name of the language in which the records are written`},
		{core.SettingsChange{LanguageMode: "user", Language: "English"},
			`a language is named only with the mode fixed; the mode "user" takes none`},
	} {
		refused.change.Version = read.Version
		_, err := workspace.ChangeSettings(refused.change)

		if err == nil || err.Error() != refused.want {
			t.Errorf("ChangeSettings(%+v) error = %v, want %q", refused.change, err, refused.want)
		}
	}
	if after := readSettings(t, workspace); !reflect.DeepEqual(after, read) {
		t.Errorf("ReadSettings() after the refusals = %+v, want %+v", after, read)
	}
}

func TestAPathOfItemTextsThroughSomethingThatIsNotAFolderIsRefused(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	read := readSettings(t, workspace)

	for _, path := range []string{"xp.db", "xp.db/texts/"} {
		_, err := workspace.ChangeSettings(core.SettingsChange{Artifact: "item_texts", Storage: "local", Path: path, Version: read.Version})

		want := fmt.Sprintf(`the path %q of item_texts passes through xp.db, which is not a folder; the texts of the items need a folder`, path)
		if err == nil || err.Error() != want {
			t.Errorf("ChangeSettings(%q) error = %v, want %q", path, err, want)
		}
	}
	if after := readSettings(t, workspace); !reflect.DeepEqual(after, read) {
		t.Errorf("ReadSettings() after the refusals = %+v, want %+v", after, read)
	}
}
