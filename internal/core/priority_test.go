package core_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestThePriorityAndWhatAnItemDependsOnAreGivenAtItsCreationAndChangedLater(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "2", "First")
	created, err := workspace.CreateStory(core.NewItem{
		Iteration: "1", Title: "a", AcceptanceCriteria: "- [x] a", Priority: "high", DependsOn: []string{"K001", "40"},
	})
	if err != nil || created.Priority != "high" || !reflect.DeepEqual(created.DependsOn, []int{1, 40}) {
		t.Fatalf("CreateStory() = %+v, %v, want it high and depending on 1 and 40", created, err)
	}
	if plain := createStory(t, workspace, "1", "b"); plain.Priority != "" || strings.Contains(files(t)["acme/repo/sample/stories/S003.md"], "priority") {
		t.Errorf("story = %+v, want no priority written", plain)
	}

	change := func(fields map[string]any) (core.Item, error) {
		return workspace.ChangeItem(core.ItemChange{Number: "2", Version: readItem(t, workspace, "2").Version, Fields: fields})
	}
	changed, err := change(map[string]any{"priority": "low", "depends_on": []string{"3"}})
	if err != nil || changed.Priority != "low" || !reflect.DeepEqual(changed.DependsOn, []int{3}) || changed.Version == created.Version {
		t.Errorf("ChangeItem() = %+v, %v, want it low, depending on 3, with another version", changed, err)
	}
	if log := lastCommits(t, "1"); log != "sample it01: S002 depends on, priority changed\n" {
		t.Errorf("log = %q", log)
	}
	if fromYAML, err := change(map[string]any{"depends_on": []any{1, "S003"}}); err != nil || !reflect.DeepEqual(fromYAML.DependsOn, []int{1, 3}) {
		t.Errorf("ChangeItem() = %+v, %v, want it depending on 1 and 3", fromYAML, err)
	}
	before := files(t)
	for says, fields := range map[string]map[string]any{
		"write insane, high, normal, low or lowest":      {"priority": "urgent"},
		`"x" is not the number of a story, spike or bug`: {"depends_on": []string{"x"}},
		"the story 2 cannot depend on itself":            {"depends_on": []string{"2"}},
		`the field "depends_on" must be a list of numbe`: {"depends_on": 3},
	} {
		checkRefused(t, "ChangeItem()", errorOf(change(fields)), says)
	}
	checkSameFiles(t, before)
	cleared, err := change(map[string]any{"priority": "", "depends_on": []string{}})
	if err != nil || cleared.Priority != "" || cleared.DependsOn != nil {
		t.Errorf("ChangeItem() = %+v, %v, want neither field", cleared, err)
	}
	done := changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	_, err = workspace.ChangeItem(core.ItemChange{Number: "2", Version: done.Version, Fields: map[string]any{"priority": "high"}})
	checkRefused(t, "ChangeItem()", err, "never changes again")
}
