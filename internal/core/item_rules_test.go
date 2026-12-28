package core_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func rulesOf(t *testing.T, workspace core.Workspace, itemType string) core.ItemRules {
	t.Helper()
	rules, err := workspace.RulesOfNew(itemType, "")
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestTheRulesOfANewItemCheckOneFieldWithTheRefusalsOfItsCreation(t *testing.T) {
	workspace := newProject(t)
	closeIteration(t, workspace, core.IterationClosing{Number: "1"})
	for itemType, refusals := range map[string]map[string]func(*core.NewItem){
		"story": {
			`the story is missing the field "title"`:               func(i *core.NewItem) { i.Title = "" },
			`the story is missing the field "acceptance_criteria"`: func(i *core.NewItem) { i.AcceptanceCriteria = "" },
			"heading of level 2":                                   func(i *core.NewItem) { i.AcceptanceCriteria = "a\n## b" },
			"only the person can validate":                         func(i *core.NewItem) { i.AcceptanceCriteria = "- [x] (client) a" },
			"write 1, 2, 3, 5, 8, 13 or 21":                        func(i *core.NewItem) { i.Points = 4 },
			"write insane, high, normal, low or lowest":            func(i *core.NewItem) { i.Priority = "urgent" },
			"goes only to an open iteration":                       func(i *core.NewItem) { i.Iteration = "1" },
			`the story is missing the field "iteration"`:           func(i *core.NewItem) { i.Iteration, i.Priority = "", "insane" },
			`"x" is not the number of a story`:                     func(i *core.NewItem) { i.DependsOn = []string{"x"} },
		},
		"spike": {`the spike is missing the field "time_box"`: func(i *core.NewItem) { i.TimeBox = "" }},
		"bug":   {`missing the field "evidence": what was seen`: func(i *core.NewItem) { i.Evidence = " \n" }},
	} {
		rules := rulesOf(t, workspace, itemType)
		for says, set := range refusals {
			checkRefused(t, "Check() of a "+itemType, errorOf(rules.Check(set)), says)
		}
	}
	for _, points := range core.StoryPoints {
		if err := errorOf(rulesOf(t, workspace, "story").Check(func(i *core.NewItem) { i.Points = points })); err != nil {
			t.Errorf("%d points, which are offered, are refused: %v", points, err)
		}
	}
	checked, err := rulesOf(t, workspace, "story").Check(func(i *core.NewItem) { i.Iteration, i.DependsOn = "it02", []string{"S007", "012"} })
	if err != nil || checked.Iteration != 2 || !slices.Equal(checked.DependsOn, []int{7, 12}) {
		t.Errorf("Check() = %+v, %v, want the numbers that were named in another way", checked, err)
	}
}

func TestTheTagsToSuggestAreThoseOfTheItemsOpenAndClosedInAlphabeticalOrder(t *testing.T) {
	workspace := newProject(t)
	for _, tags := range [][]string{{"ux", "docs", "água", "acao"}, {"api", "cli", "docs", "ação"}, {"cli", "docs"}, {"gone"}} {
		if _, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "- [x] a", Tags: tags}); err != nil {
			t.Fatal(err)
		}
	}
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "discarded", Reason: "a"})
	deleteItem(t, workspace, "4")

	if got, want := rulesOf(t, workspace, "bug").UsedTags(), []string{"acao", "ação", "água", "api", "cli", "docs", "ux"}; !slices.Equal(got, want) {
		t.Errorf("UsedTags() = %q, want %q", got, want)
	}
}

func TestANewItemIsShownAsItWouldBeWithNothingWritten(t *testing.T) {
	workspace := newProject(t)
	before := files(t)
	asked := core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "One\nTwo", Points: 3}

	shown, err := rulesOf(t, workspace, "story").Preview(asked)

	checkSameFiles(t, before)
	if err != nil || shown.Number != 0 || shown.Path != "" || shown.Title != "a" || shown.Status != "pending" || len(shown.Sections) != 1 {
		t.Fatalf("Preview() = %+v, %v", shown, err)
	}
	created, err := workspace.CreateStory(asked)
	if err != nil || shown.Sections[0].Heading != created.Sections[0].Heading || shown.Sections[0].Text != created.Sections[0].Text || !strings.HasPrefix(shown.Sections[0].Text, "- [ ] ") {
		t.Errorf("shown %+v and created %+v (%v), want the same text", shown.Sections, created.Sections, err)
	}
}

func TestWithNoOpenIterationTheRulesAreOfTheBacklog(t *testing.T) {
	workspace := newProject(t)
	for _, number := range []string{"1", "2"} {
		closeIteration(t, workspace, core.IterationClosing{Number: number})
	}

	shown, err := rulesOf(t, workspace, "story").Preview(core.NewItem{Title: "a"})
	if err != nil || shown.Title != "a" || shown.Iteration != 0 {
		t.Errorf("Preview() = %+v, %v, want the item with only its title", shown, err)
	}
}

func TestWhatANewItemIsMissingIsToldInTheOrderInWhichItIsAsked(t *testing.T) {
	for itemType, want := range map[string][]string{
		"story": {"title", "acceptance_criteria"}, "spike": {"title", "uncertainties", "time_box"}, "bug": {"title", "evidence"},
	} {
		if got := (core.NewItem{}).Missing(itemType); !slices.Equal(got, []string{"title"}) {
			t.Errorf("a %s with nothing is missing %v, want only the title for the backlog", itemType, got)
		}
		if got := (core.NewItem{Iteration: "1"}).Missing(itemType); !slices.Equal(got, want) {
			t.Errorf("a %s with only its iteration is missing %v, want %v", itemType, got, want)
		}
	}
	if got := (core.NewItem{Title: "a", Evidence: "b", Iteration: "1"}).Missing("bug"); len(got) != 0 {
		t.Errorf("a whole bug is missing %v", got)
	}
}
