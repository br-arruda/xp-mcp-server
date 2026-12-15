package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAFieldNamedTextIsAnOrdinaryFieldOfTheDocument(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	document := map[string]any{"acceptance_criteria": []any{"It works."}, "text": "a description"}
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Free field", Document: document})

	written, writeErr := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Context.\n", Append: true})
	changed, changeErr := workspace.ChangeItem(core.ItemChange{Label: "14a", Version: read.Version, Title: "Edited"})
	whole, listErr := workspace.ReadIteration("", "1")

	if writeErr != nil || written.Text != "Context.\n" {
		t.Errorf("ChangeText() = %+v, error %v; want the text written", written, writeErr)
	}
	if changeErr != nil || changed.Document["text"] != "a description" || changed.TextPlace == nil {
		t.Errorf("ChangeItem() = %+v, error %v; want the free field kept and the place of the text apart", changed, changeErr)
	}
	if listErr != nil || len(whole.Items) != 1 || whole.Items[0].TextPlace == nil {
		t.Errorf("ReadIteration() = %+v, error %v; want the item with the place of its text", whole, listErr)
	}
}

func TestARecordedPlaceThatIsNotOneTheServerWritesRefusesItsTextAndBreaksNothingElse(t *testing.T) {
	for name, place := range map[string]string{
		"not an object":          `'"a description"'`,
		"another storage":        `json('{"storage":"github","path":"iterations/1/14a.md"}')`,
		"outside the project":    `json('{"storage":"local","path":"../../../../../../outside.md"}')`,
		"outside the repository": `json('{"storage":"repository","path":"../../outside.md"}')`,
		"absolute":               `json('{"storage":"local","path":"/tmp/outside.md"}')`,
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			createProject(t, workspace, "feature-a")
			createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
			createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14a", Title: "Bad place", Document: criteria()})
			createStory(t, workspace, core.NewItem{Iteration: "1", Label: "14b", Title: "Other", Document: criteria()})
			if err := execBypassingTheProduct(t, databaseOf(home, "feature-a"),
				`UPDATE records SET document = json_set(document, '$.text_place', `+place+`) WHERE label = '14a'`); err != nil {
				t.Fatal(err)
			}

			_, readErr := workspace.ReadText(core.ItemLabels{Label: "14a"})
			_, writeErr := workspace.ChangeText(core.TextChange{Label: "14a", Text: "Out.\n", Append: true})

			for _, err := range []error{readErr, writeErr} {
				if err == nil || !strings.HasPrefix(err.Error(), `the place recorded for the text of story "14a" is not one the server writes`) {
					t.Errorf("reading or writing the text error = %v, want it refused naming the story", err)
				}
			}
			if _, err := workspace.ReadItem(core.ItemLabels{Label: "14a"}); err != nil {
				t.Errorf("ReadItem() error = %v, want the story read", err)
			}
			if whole, err := workspace.ReadIteration("", "1"); err != nil || len(whole.Items) != 2 {
				t.Errorf("ReadIteration() = %+v, error %v; want both stories", whole, err)
			}
			if _, err := workspace.ChangeText(core.TextChange{Label: "14b", Text: "Fine.\n", Append: true}); err != nil {
				t.Errorf("ChangeText() of another story error = %v, want it written", err)
			}
			for _, outside := range []string{filepath.Join(home, "outside.md"), "/tmp/outside.md", "/outside.md"} {
				if _, err := os.Stat(outside); err == nil {
					t.Errorf("%s was written", outside)
				}
			}
		})
	}
}
