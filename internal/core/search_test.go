package core_test

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func search(t *testing.T, workspace core.Workspace, words string, filter core.ItemFilter) (found map[int]string) {
	t.Helper()
	items, err := workspace.SearchItems(words, filter)
	if err != nil {
		t.Fatalf("SearchItems(%q) error = %v", words, err)
	}
	found = map[int]string{}
	for _, item := range items.Items {
		found[item.Number] = item.Line
	}
	return found
}

func createToSearch(t *testing.T, workspace core.Workspace) {
	t.Helper()
	for _, item := range []core.NewItem{
		{Title: "Corrigir a gravação", AcceptanceCriteria: "- The file is kept."},
		{Title: "Sign in", AcceptanceCriteria: "- The mail arrives.\n- The LINK opens the page.", Tags: []string{"mail"}, Origin: "Asked by the shop"},
	} {
		item.Iteration = "1"
		if _, err := workspace.CreateStory(item); err != nil {
			t.Fatal(err)
		}
	}
	createSpike(t, workspace, "2", "Which library sends mail")
}

func TestASearchFindsTheItemsThatHaveEveryWordAnywhereWhateverTheCaseAndTheAccents(t *testing.T) {
	workspace := newProject(t)
	createToSearch(t, workspace)

	for words, want := range map[string]map[int]string{
		"gravacao":          {1: "Corrigir a gravação"},
		"GRAVAÇÃO corr":     {1: "Corrigir a gravação"},
		"grava\u0063\u0327": {1: "Corrigir a gravação"},
		"link":              {2: "- [ ] The LINK opens the page."},
		"link shop":         {2: "Asked by the shop"},
		"mail":              {2: "mail", 3: "Which library sends mail"},
		"mail file":         {},
		"pending":           {},
	} {
		if found := search(t, workspace, words, core.ItemFilter{}); !reflect.DeepEqual(found, want) {
			t.Errorf("SearchItems(%q) = %v, want %v", words, found, want)
		}
	}
}

func TestASearchIsOfWhatIsOpenUnlessAnotherStatusIsAskedForAndIsNarrowedByTypeAndTag(t *testing.T) {
	workspace := newProject(t)
	createToSearch(t, workspace)
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "discarded", Reason: "Not wanted"})

	for _, search := range []struct {
		filter core.ItemFilter
		want   []int
	}{
		{core.ItemFilter{}, []int{3}},
		{core.ItemFilter{Status: "open"}, []int{3}},
		{core.ItemFilter{Status: "discarded"}, []int{2}},
		{core.ItemFilter{Status: "all"}, []int{3, 2}},
		{core.ItemFilter{Status: "all", Type: "spike"}, []int{3}},
		{core.ItemFilter{Status: "all", Tags: []string{"Mail"}}, []int{2}},
	} {
		items, err := workspace.SearchItems("mail", search.filter)
		var numbers []int
		for _, item := range items.Items {
			numbers = append(numbers, item.Number)
		}
		if err != nil || !reflect.DeepEqual(numbers, search.want) {
			t.Errorf("SearchItems(%+v) = %v, %v, want %v", search.filter, numbers, err, search.want)
		}
	}
}

func TestASearchWithNoWordOrWithAStatusOrATypeThatThereIsNotIsRefused(t *testing.T) {
	workspace := newProject(t)
	checkRefused(t, "no word", errorOf(workspace.SearchItems(" \u0301 ", core.ItemFilter{})), "give at least one word")
	checkRefused(t, "a status", errorOf(workspace.SearchItems("a", core.ItemFilter{Status: "closed"})), `unknown item status "closed"`, `"open"`, `"all"`, `"done"`)
	checkRefused(t, "a type", errorOf(workspace.SearchItems("a", core.ItemFilter{Type: "epic"})), `unknown type "epic"`, "story, spike or bug")
}

func TestALongLineIsCutAroundTheWordThatWasFoundInIt(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	before, after := strings.Repeat("é antes ", 40), strings.Repeat(" depois", 40)
	replaceByHand(t, "sample/it01/S001.md", "It works.", before+"needle"+after)

	line := search(t, workspace, "needle", core.ItemFilter{})[1]

	if size := utf8.RuneCountInString(line); size > 82 || !strings.HasPrefix(line, "…") || !strings.HasSuffix(line, "…") || !strings.Contains(line, "antes needle depois") {
		t.Errorf("the line = %q, of %d characters, want a short one with the word inside", line, size)
	}
}

func TestASearchReadsAlsoAFileWhoseFieldsAreBroken(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	replaceByHand(t, "sample/it01/S001.md", "title: Story", "title: \"Story")

	if found := search(t, workspace, "works", core.ItemFilter{}); found[1] != "- [x] It works." {
		t.Errorf("SearchItems() = %v, want the story, whose text can be read", found)
	}
}

func TestASearchLooksAlsoWhereTheCodeOfASpikeIs(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "Library")
	const code = "spike/sending@1a2b3c4:lab"
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done", Findings: "It does.", Code: code})

	if found := search(t, workspace, "sending", core.ItemFilter{Status: "all"}); found[1] != code {
		t.Errorf("SearchItems() = %v, want the spike by its code %s", found, code)
	}
}

func TestASearchFindsAnItemByItsThemeAsTheTagThatItIsReadAs(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	giveTheme(t, "sample/it01/S001.md", "Access Control")

	if found := search(t, workspace, "access-control", core.ItemFilter{}); found[1] != "access-control" {
		t.Errorf("SearchItems() = %v, want the story by the tag of its theme", found)
	}
}

func TestASearchOfWhatMayBeClosedHasTheNewestIterationFirst(t *testing.T) {
	workspace := newProject(t)
	for _, iteration := range []string{"1", "2", "1", "2"} {
		createStory(t, workspace, iteration, "Needle")
	}
	numbersIn := func(status string) (numbers []int) {
		items, err := workspace.SearchItems("needle", core.ItemFilter{Status: status})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items.Items {
			numbers = append(numbers, item.Number)
		}
		return numbers
	}
	if open, all := numbersIn("open"), numbersIn("all"); !reflect.DeepEqual(open, []int{1, 3, 2, 4}) || !reflect.DeepEqual(all, []int{2, 4, 1, 3}) {
		t.Errorf("found %v open and %v of all, want 1 3 2 4 and 2 4 1 3", open, all)
	}
	for _, number := range []string{"1", "2"} {
		changeStatus(t, workspace, core.StatusChange{Number: number, Status: "done"})
	}
	for _, number := range []string{"3", "4"} {
		changeStatus(t, workspace, core.StatusChange{Number: number, Status: "discarded", Reason: "Not wanted"})
	}
	if done, discarded := numbersIn("done"), numbersIn("discarded"); !reflect.DeepEqual(done, []int{2, 1}) || !reflect.DeepEqual(discarded, []int{4, 3}) {
		t.Errorf("found %v done and %v discarded, want 2 1 and 4 3", done, discarded)
	}
}
