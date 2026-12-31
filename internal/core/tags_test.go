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
	if content := files(t)["sample/stories/S001.md"]; strings.Contains(content, "tags") {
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

func TestTagsEditedInTheFileAreWrittenInLowerCaseEachOnceAndWhatIsNoWordIsRefused(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	read := readFile(t, workspace, "1")

	item, err := saveFile(workspace, read, edited(t, read.Content, "status: pending\n", "status: pending\ntags:\n  - Docs\n  - cli # mine\n  - docs\n"))

	if err != nil || !reflect.DeepEqual(item.Tags, []string{"docs", "cli"}) {
		t.Errorf("ChangeItemFile() = %+v, %v, want the tags docs and cli", item, err)
	}
	if content := files(t)[storyFile]; !strings.Contains(content, "\ntags: [docs, cli]\n") {
		t.Errorf("the file is\n%s\nwant the tags on one line", content)
	}
	read = readFile(t, workspace, "1")
	before := files(t)
	_, err = saveFile(workspace, read, edited(t, read.Content, "tags: [docs, cli]", "tags: [docs, two words]"))
	checkRefused(t, "ChangeItemFile()", err, `"two words" in the field "tags" is not a word`)
	checkSameFiles(t, before)
}

func TestTheTagsThatTwoHostsChangeApartAreJoinedWithTheAdditionsOfBothAndTheRemovals(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "a")
	createStory(t, here, "1", "b")
	for _, number := range []string{"1", "2"} {
		if _, err := changeFields(here, t, number, map[string]any{"tags": []string{"cli", "docs"}}); err != nil {
			t.Fatal(err)
		}
	}
	there := h.on(t, "there")
	readBacklog(t, there)
	back := h.away(t)
	for number, tags := range map[string][]string{"1": {"cli", "docs", "ux"}, "2": {"docs", "api"}} {
		if _, err := changeFields(there, t, number, map[string]any{"tags": tags}); err != nil {
			t.Fatal(err)
		}
	}
	here = h.on(t, "here")
	for number, tags := range map[string][]string{"1": {"cli", "docs", "perf"}, "2": {"docs"}} {
		if _, err := changeFields(here, t, number, map[string]any{"tags": tags}); err != nil {
			t.Fatal(err)
		}
	}
	back()
	for _, name := range []string{"there", "here"} {
		if _, err := h.on(t, name).Sync(); err != nil {
			t.Fatal(err)
		}
	}

	here = h.on(t, "here")
	for number, want := range map[string][]string{"1": {"cli", "docs", "perf", "ux"}, "2": {"docs", "api"}} {
		if item := readItem(t, here, number); !reflect.DeepEqual(item.Tags, want) || len(item.Problems) > 0 {
			t.Errorf("%s = %+v, want the tags %q", number, item, want)
		}
	}
}

func TestTheListsHaveTheTagsAndAreNarrowedToTheItemsThatHaveAllOfThoseGiven(t *testing.T) {
	workspace := newProject(t)
	for _, tags := range [][]string{{"cli", "docs"}, {"cli"}, nil} {
		if _, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "- a", Tags: tags}); err != nil {
			t.Fatal(err)
		}
	}
	numbersOf := func(items core.Items) (numbers []int) {
		for _, item := range items.Items {
			numbers = append(numbers, item.Number)
		}
		return numbers
	}
	for given, want := range map[string][]int{"": {1, 2, 3}, "cli": {1, 2}, " DOCS,cli": {1}, "docs,ux": nil} {
		var tags []string
		if given != "" {
			tags = strings.Split(given, ",")
		}
		items, err := workspace.ReadItems(core.ItemFilter{Tags: tags})
		if err != nil || !reflect.DeepEqual(numbersOf(items), want) {
			t.Errorf("ReadItems(%q) = %v, %v, want %v", given, numbersOf(items), err, want)
		}
	}
	if items, _ := workspace.ReadItems(core.ItemFilter{}); !reflect.DeepEqual(items.Items[0].Tags, []string{"cli", "docs"}) {
		t.Errorf("the first item = %+v, want its tags", items.Items[0])
	}
	backlog := readBacklog(t, workspace)
	if ready := backlog.Iterations[0].Ready; !reflect.DeepEqual(ready[1].Tags, []string{"cli"}) || !ready[0].HasTags([]string{"Docs ", "cli"}) || ready[1].HasTags([]string{"docs"}) {
		t.Errorf("the backlog = %+v, want the tags of each item", ready)
	}
}
