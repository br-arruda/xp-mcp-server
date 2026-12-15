package server_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

type settings struct {
	Project string `json:"project"`
	Storage []struct {
		Artifact string `json:"artifact"`
		Storage  string `json:"storage"`
		Path     string `json:"path"`
		Resolved string `json:"resolved"`
	} `json:"storage"`
	Version string `json:"version"`
	Moved   string `json:"moved"`
}

func TestReadSettingsAnswersWhereEachArtifactLivesAndChangeSettingsChangesOneSayingNoFileMoved(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})

	var read, changed, again settings
	callTool(t, session, "read_settings", map[string]any{"project": "feature-a"}, &read)
	callTool(t, session, "change_settings", map[string]any{
		"artifact": "item_texts", "storage": "repository", "path": "docs/iterations/", "version": read.Version,
	}, &changed)
	callTool(t, session, "read_settings", map[string]any{}, &again)

	folder := filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a"))
	if last := read.Storage[4]; len(read.Storage) != 5 || last.Artifact != "item_texts" || last.Storage != "local" ||
		last.Path != "iterations/" || last.Resolved != filepath.Join(folder, "iterations") || read.Version == "" {
		t.Errorf("read_settings returned %+v, want the five artifacts, item_texts local in the folder of the project", read)
	}
	if last := changed.Storage[4]; last.Storage != "repository" || last.Resolved != "docs/iterations/" ||
		!strings.HasPrefix(changed.Moved, "No file was moved") {
		t.Errorf("change_settings returned %+v, want item_texts in the repository and the sentence that no file was moved", changed)
	}
	if again.Moved != "" || !reflect.DeepEqual(again.Storage, changed.Storage) || again.Version != changed.Version {
		t.Errorf("read_settings after the change returned %+v, want the settings that change_settings answered", again)
	}
	stale := callToolError(t, session, "change_settings", map[string]any{
		"artifact": "spikes", "storage": "local", "path": "spikes/", "version": read.Version,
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
