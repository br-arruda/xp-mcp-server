package server_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestReadSettingsAnswersWhereEachArtifactLivesAndChangeSettingsChangesOneSayingNoFileMoved(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})

	var read, changed, again core.Settings
	callTool(t, session, "read_settings", map[string]any{"project": "feature-a"}, &read)
	callTool(t, session, "change_settings", map[string]any{
		"artifact": "spikes", "storage": "repository", "path": "lab/", "version": read.Version,
	}, &changed)
	callTool(t, session, "read_settings", map[string]any{}, &again)

	folder := filepath.Join(home, ".local/share/xp/acme/projects/feature-a")
	if len(read.Storage) != 4 || read.Storage[3] != (core.Destination{Artifact: "spikes", Storage: "local", Resolved: filepath.Join(folder, "spikes/KNNN")}) ||
		read.Sections["findings"] != "Findings" || read.Version == "" {
		t.Errorf("read_settings returned %+v, want the four artifacts and the headings of the sections", read)
	}
	if changed.Storage[3] != (core.Destination{Artifact: "spikes", Storage: "repository", Path: "lab/", Resolved: "lab/"}) ||
		!strings.HasPrefix(changed.Moved, "No file was moved") {
		t.Errorf("change_settings returned %+v, want the spikes under lab/ and the sentence that no file was moved", changed)
	}
	if again.Moved != "" || !reflect.DeepEqual(again.Storage, changed.Storage) || again.Version != changed.Version {
		t.Errorf("read_settings after the change returned %+v, want the settings that change_settings answered", again)
	}
	stale := callToolError(t, session, "change_settings", map[string]any{
		"artifact": "spikes", "storage": "local", "version": read.Version,
	})
	if !strings.HasPrefix(stale, `the settings of project "feature-a" changed since version `+read.Version) ||
		!strings.Contains(stale, `"version":"`+changed.Version+`"`) {
		t.Errorf("change_settings with a stale version error = %q, want the refusal with the current settings", stale)
	}
	if refused := callToolError(t, session, "change_settings", map[string]any{
		"artifact": "spikes", "storage": "github", "path": "spikes/", "version": changed.Version,
	}); refused != `the storage "github" is neither repository nor local` {
		t.Errorf("change_settings with another storage error = %q, want the refusal of the core", refused)
	}
}

func TestAServerFollowsTheConfigurationThatChangesWhileItRuns(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	config := filepath.Join(home, ".config/xp/config.toml")
	write := func(content string) {
		if err := errors.Join(os.MkdirAll(filepath.Dir(config), 0o700), os.WriteFile(config, []byte(content+gittest.Programs(t)), 0o600)); err != nil {
			t.Fatal(err)
		}
	}

	write("folder = \"records\"\n")
	refused := callToolError(t, session, "create_project", map[string]any{"label": "feature-a"})
	write("folder = \"~/records\"\n")
	var created core.Project
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &created)

	if !strings.HasPrefix(refused, config+":1: ") {
		t.Errorf("create_project with a broken configuration error = %q, want the file and the line", refused)
	}
	if want := filepath.Join(home, "records/acme/projects/feature-a"); created.Path != want {
		t.Errorf("create_project returned %+v, want it in %s", created, want)
	}
}

func TestChangeSettingsChangesTheLanguageAndReadSettingsAnswersIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})

	var read, changed, again core.Settings
	callTool(t, session, "read_settings", map[string]any{}, &read)
	callTool(t, session, "change_settings", map[string]any{
		"language_mode": "fixed", "language": "Português do Brasil", "version": read.Version,
	}, &changed)
	callTool(t, session, "read_settings", map[string]any{}, &again)

	if read.Language.Mode != "repository" || read.Language.Language != "" {
		t.Errorf("read_settings returned the language %+v, want the mode repository", read.Language)
	}
	if changed.Language.Mode != "fixed" || changed.Language.Language != "Português do Brasil" || changed.Moved != "" ||
		changed.Version == read.Version {
		t.Errorf("change_settings returned %+v, want the language fixed as written, a new version and nothing about files", changed)
	}
	if !reflect.DeepEqual(again, changed) {
		t.Errorf("read_settings after the change returned %+v, want what change_settings answered, %+v", again, changed)
	}
	if refused := callToolError(t, session, "change_settings", map[string]any{
		"language_mode": "fixed", "version": changed.Version,
	}); refused != "the language mode fixed needs the name of the language in which the records are written" {
		t.Errorf("change_settings with fixed and no language error = %q, want the refusal of the core", refused)
	}
}

func TestChangeSettingsSaysThatTheProjectUsesNoWorktrees(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	var read, changed core.Settings
	callTool(t, session, "read_settings", map[string]any{}, &read)

	callTool(t, session, "change_settings", map[string]any{"worktrees": "none", "version": read.Version}, &changed)

	if read.Worktrees != "used" || changed.Worktrees != "none" {
		t.Errorf("the worktrees were %q and are %q, want used and none", read.Worktrees, changed.Worktrees)
	}
}

func TestChangeSettingsSaysThatTheRecordsArePublicAndWhetherItemsAreCited(t *testing.T) {
	session := newSession(t)
	var read, public, never core.Settings
	callTool(t, session, "read_settings", map[string]any{}, &read)

	callTool(t, session, "change_settings", map[string]any{"visibility": "public", "version": read.Version}, &public)
	callTool(t, session, "change_settings", map[string]any{"citations": "never", "version": public.Version}, &never)

	if read.TextsForOthers != "name no item" || public.TextsForOthers != "cite an item by its link" || never.TextsForOthers != "name no item" {
		t.Errorf("the texts for others were %q, then %q with public records and %q with no citations", read.TextsForOthers, public.TextsForOthers, never.TextsForOthers)
	}
}

func TestChangeSettingsChangesTheHeadingOfASection(t *testing.T) {
	session := newSession(t)
	var read, changed core.Settings
	callTool(t, session, "read_settings", map[string]any{}, &read)

	callTool(t, session, "change_settings", map[string]any{"section": "findings", "heading": "Descobertas", "version": read.Version}, &changed)

	if changed.Sections["findings"] != "Descobertas" || changed.Sections["uncertainties"] != "Uncertainties" {
		t.Errorf("change_settings returned %+v, want the new heading beside the others", changed)
	}
	refused := callToolError(t, session, "change_settings", map[string]any{"section": "acceptance_criteria", "heading": "Criteria", "version": changed.Version})
	if !strings.Contains(refused, "in the records 1") {
		t.Errorf("change_settings of a heading in use error = %q, want the records that have it", refused)
	}
}
