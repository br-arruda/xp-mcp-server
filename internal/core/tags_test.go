package core_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnItemIsCreatedWithItsTagsInLowerCaseEachOnce(t *testing.T) {
	workspace := newProject(t)
	for _, create := range []func(core.Workspace, core.NewItem) (core.Item, error){core.Workspace.CreateStory, core.Workspace.CreateSpike, core.Workspace.CreateBug} {
		item, err := create(workspace, core.NewItem{
			Iteration: "1", Title: "a", AcceptanceCriteria: "- a", Uncertainties: "a", TimeBox: "1h", Evidence: "a",
			Tags: []string{"Docs", " cli ", "docs"},
		})
		if err != nil || !reflect.DeepEqual(item.Tags, []string{"docs", "cli"}) {
			t.Errorf("created %+v, %v, want the tags docs and cli", item, err)
		}
	}
	before := files(t)
	_, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "- a", Tags: []string{"docs", "two words"}})
	checkRefused(t, "CreateStory()", err, `"two words" is not a tag`)
	checkSameFiles(t, before)
}

func TestTheTagsOfAnItemAreChangedWholeAndTakenAwayWithNone(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")

	changed, err := changeFields(workspace, t, "1", map[string]any{"tags": []any{"UX", "cli", "ux"}})
	if err != nil || !reflect.DeepEqual(changed.Tags, []string{"ux", "cli"}) {
		t.Errorf("ChangeItem() = %+v, %v, want the tags ux and cli", changed, err)
	}
	if changed, err := changeFields(workspace, t, "1", map[string]any{"tags": []string{}}); err != nil || changed.Tags != nil {
		t.Errorf("ChangeItem() = %+v, %v, want no tags", changed, err)
	}
	if content := files(t)["sample/it01/S001.md"]; strings.Contains(content, "tags") {
		t.Errorf("the file = %s, want no field tags", content)
	}
	before := files(t)
	for says, fields := range map[string]map[string]any{
		`"a b" is not a tag`:                       {"tags": []string{"a b"}},
		`the field "tags" must be a list of words`: {"tags": "docs"},
	} {
		checkRefused(t, "ChangeItem()", errorOf(changeFields(workspace, t, "1", fields)), says)
	}
	checkSameFiles(t, before)
}
