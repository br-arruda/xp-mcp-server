package records_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	unplannedStory = "sample/stories/S080.md"
	unplannedSpike = "sample/spikes/K081/README.md"
	unplannedBug   = "sample/bugs/B082.md"
)

func titleAlone(more string) string { return "---\nstatus: pending\n" + more + "---\n# a\n" }

func treeWithBacklog(files map[string]string) fstest.MapFS {
	tree := sampleTree()
	maps.Copy(tree, treeOf(files))
	return tree
}

func TestAnItemInTheBacklogIsReadWithNoIterationAndNeedsOnlyATitle(t *testing.T) {
	project := readWithoutProblems(t, treeWithBacklog(map[string]string{
		unplannedStory: titleAlone(""), unplannedSpike: titleAlone(""), unplannedBug: titleAlone(""), "sample/stories/notes.md": "mine",
	}))

	var got []string
	for _, item := range project.Backlog {
		if item.Iteration != 0 || !item.IsUnplanned() || item.Title != "a" {
			t.Errorf("item = %+v, want one with its title and no iteration", item)
		}
		got = append(got, item.Path)
	}
	if want := []string{unplannedStory, unplannedSpike, unplannedBug}; !slices.Equal(got, want) {
		t.Errorf("backlog = %v, want %v", got, want)
	}
	if len(project.Iterations) != 1 || project.Iterations[0].Items[0].IsUnplanned() {
		t.Errorf("iterations = %+v, want the one that there is, with its items", project.Iterations)
	}
	if all := project.Items(); len(all) != 5 || all[4].Path != unplannedBug {
		t.Errorf("Items() = %+v, want the ones of the iterations and then the ones of the backlog", all)
	}
	if _, last := project.LastNumbers(); last != 82 || !project.IsTaken(81) {
		t.Errorf("the last number is %d, want the one of the backlog", last)
	}
}

func TestWhatIsWrongInTheBacklogIsTold(t *testing.T) {
	project := read(t, treeWithBacklog(map[string]string{
		"sample/bugs/B066.md": titleAlone(""), unplannedStory: "---\nstatus: pending\npriority: urgent\n---\n# a\n", "sample/stories/s-90.md": "a", "sample/stories/old/S091.md": titleAlone(""),
		"sample/Stories/S092.md": titleAlone(""), "sample/S093.md": titleAlone(""),
	}))

	slices.SortFunc(project.Problems, func(a, b records.Problem) int { return strings.Compare(a.Path+a.Text, b.Path+b.Text) })
	outside := "a story outside the folder of its type is not read; move it into sample/stories"
	checkProblems(t, project, []expected{
		{"sample/S093.md", 0, outside}, {"sample/Stories/S092.md", 0, outside},
		{"sample/bugs/B066.md", 0, "the number 66 is also the number of sample/stories/S066.md"},
		{unplannedStory, 3, `the field "priority" is "urgent"`},
		{"sample/stories/old/S091.md", 0, outside}, {"sample/stories/s-90.md", 0, "rename it to S090.md"},
	})
	if _, last := project.LastNumbers(); last != 93 {
		t.Errorf("the last number is %d, want also the ones that are not read", last)
	}
}

func TestWhatCannotBeInTheBacklogContradictsItsPlace(t *testing.T) {
	for name, c := range map[string]struct{ content, says string }{
		"a pending item":      {titleAlone(""), ""},
		"a discarded item":    {"---\nstatus: discarded\ndiscard_reason: b\n---\n# a\n", ""},
		"an item in progress": {strings.Replace(titleAlone(""), "pending", "in_progress", 1), "is in_progress, but is in no iteration; move it to an open iteration, or put it back to pending"},
		"a done item":         {strings.Replace(titleAlone("closed_at: 2026-12-02\n"), "pending", "done", 1), "is done, but is in no iteration; another host may have taken it to the backlog meanwhile; write in the field \"iteration\" the iteration where it was done, such as 1"},
		"an insane item":      {titleAlone("priority: insane\n"), "is insane, but is in no iteration; move it to an open iteration, or give it another priority"},
	} {
		project := read(t, treeWithBacklog(map[string]string{unplannedStory: c.content}))

		checkProblems(t, project, nil)
		project.Problems = project.Contradictions
		var want []expected
		if c.says != "" {
			want = []expected{{unplannedStory, 0, c.says}}
		}
		t.Log(name)
		checkProblems(t, project, want)
	}
}

func TestAnItemIsCreatedInTheBacklogWithWhatIsKnown(t *testing.T) {
	project := read(t, sampleTree())
	start := "---\nstatus: pending\ncreated_at: " + createdAt + "\nupdated_at: " + createdAt + "\n---\n# a\n"

	file, err := project.NewStory(records.NewStory{Title: "a", CreatedAt: createdAt})
	checkFile(t, file, err, "sample/stories/S075.md", start)
	file, err = project.NewBug(records.NewBug{Title: "a", CreatedAt: createdAt})
	checkFile(t, file, err, "sample/bugs/B075.md", start)
	file, err = project.NewSpike(records.NewSpike{Title: "a", CreatedAt: createdAt, Uncertainties: "One"})
	checkFile(t, file, err, "sample/spikes/K075/README.md", start+"\n## Uncertainties\n\nOne\n")
}

func TestTheBacklogIsAPlaceOfRecords(t *testing.T) {
	for file, want := range map[string]string{
		unplannedStory: "S080.md", unplannedSpike: "K081", "sample/spikes/K081/code/main.go": "K081",
		"sample/backlog/S080.md": "", "sample/stories/iteration.md": "", "sample/Stories/S080.md": "", "sample/stories": "",
	} {
		if got := records.RecordOf(file); got != want {
			t.Errorf("RecordOf(%q) = %q, want %q", file, got, want)
		}
	}
	if itemType, number, isItem := records.ItemOf(unplannedSpike); itemType != "spike" || number != 81 || !isItem {
		t.Errorf("ItemOf() = %s, %d, %v", itemType, number, isItem)
	}
	if got := records.Describe(unplannedBug); got != "bug 82 of sample" {
		t.Errorf("Describe() = %q", got)
	}
	iterations, items := records.Numbered([]string{unplannedStory, unplannedSpike, iterationPath})
	if len(iterations) != 1 || items[80] != unplannedStory || items[81] != "sample/spikes/K081" {
		t.Errorf("Numbered() = %v, %v", iterations, items)
	}
}

func TestATextOfAnItemInTheBacklogMayBeTakenAway(t *testing.T) {
	project := read(t, treeWithBacklog(map[string]string{unplannedStory: titleAlone("") + "\n## Acceptance criteria\n\n- [ ] One\n"}))
	content, err := project.Content(unplannedStory)
	if err != nil {
		t.Fatal(err)
	}

	changed, err := project.Change(unplannedStory, content, records.SetSection("acceptance_criteria", ""))

	if err != nil || strings.TrimSpace(string(changed)) != strings.TrimSpace(titleAlone("")) {
		t.Errorf("Change() = %q, %v, want no section", changed, err)
	}
}
