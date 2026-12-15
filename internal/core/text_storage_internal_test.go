package core

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestWithoutTheRootOfACheckoutATextInTheRepositoryIsRefusedInWords(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace, err := OpenWorkspace(gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateIteration(NewIteration{Label: "1", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	settings, err := workspace.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ChangeSettings(SettingsChange{
		Artifact: itemTexts, Storage: storageRepository, Path: "docs/iterations/", Version: settings.Version,
	}); err != nil {
		t.Fatal(err)
	}
	workspace.root = ""

	_, readErr := workspace.ReadText(ItemLabels{Label: "1", Type: iterationType})
	_, writeErr := workspace.ChangeText(TextChange{Label: "1", Type: iterationType, Text: "Refused.\n", Append: true})

	want := `the text of iteration "1" is kept in the repository, at docs/iterations/1.md, and the server was not started ` +
		"inside a checkout that can hold it, so it is neither read nor written"
	for _, err := range []error{readErr, writeErr} {
		if err == nil || err.Error() != want {
			t.Errorf("reading or writing the text error = %v, want %q", err, want)
		}
	}
}
