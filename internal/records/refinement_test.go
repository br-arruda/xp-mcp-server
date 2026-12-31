package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	toRefine = "needs_refinement: true\n"
	inSixth  = "iteration: 6\n"
)

func treeToRefine(content string) map[string]string {
	return map[string]string{storyPath: content}
}

func TestAnItemThatNeedsRefinementMayHaveOnlyATitleAlsoInAnIteration(t *testing.T) {
	project := readWithoutProblems(t, treeWithBacklog(map[string]string{
		storyPath: titleAlone(inSixth + toRefine), "sample/spikes/K083/README.md": titleAlone(inSixth + toRefine), "sample/bugs/B082.md": titleAlone(inSixth + toRefine), unplannedStory: titleAlone(toRefine),
	}))

	for _, item := range project.Items() {
		if item.Title == "a" && !item.NeedsRefinement {
			t.Errorf("item = %+v, want one that needs refinement", item)
		}
	}
}

func TestTheFieldOfTheRefinementIsWrittenOnlyWhenTrue(t *testing.T) {
	project := read(t, treeWithBacklog(treeToRefine(titleAlone("needs_refinement: false\n"+inSixth)+"\n## Acceptance criteria\n\n- [ ] One\n")))

	checkProblems(t, project, []expected{{storyPath, 3, `the field "needs_refinement" is "false"; write true, or take the field out`}})
}

func TestAnItemIsCreatedWithTheMarkOfTheRefinement(t *testing.T) {
	project := read(t, sampleTree())
	start := "---\nstatus: pending\niteration: 6\nneeds_refinement: true\ncreated_at: " + createdAt + "\nupdated_at: " + createdAt + "\n---\n# a\n"

	file, err := project.NewStory(records.NewStory{Iteration: 6, Title: "a", NeedsRefinement: true, CreatedAt: createdAt})
	checkFile(t, file, err, "sample/stories/S075.md", start)
	file, err = project.NewSpike(records.NewSpike{Iteration: 6, Title: "a", NeedsRefinement: true, CreatedAt: createdAt})
	checkFile(t, file, err, "sample/spikes/K075/README.md", start)
	file, err = project.NewBug(records.NewBug{Title: "a", NeedsRefinement: true, CreatedAt: createdAt})
	checkFile(t, file, err, "sample/bugs/B075.md", strings.Replace(start, inSixth, "", 1))
}

func TestTheMarkOfTheRefinementGoesAwayInAnIterationOnlyWithWhatTheItemNeeds(t *testing.T) {
	project := read(t, treeWithBacklog(treeToRefine(titleAlone(inSixth+toRefine))))
	content := []byte(titleAlone(inSixth + toRefine))

	_, err := project.Change(storyPath, content, records.RemoveField("needs_refinement"))
	if err == nil || !strings.Contains(err.Error(), `the section "## Acceptance criteria" is missing`) {
		t.Errorf("Change() = %v, want what is missing", err)
	}
	refined, err := project.Change(storyPath, content, records.SetSection("acceptance_criteria", "- One"), records.RemoveField("needs_refinement"))
	if want := titleAlone(inSixth) + "\n## Acceptance criteria\n\n- [ ] One\n"; err != nil || string(refined) != want {
		t.Errorf("Change() = %q, %v, want %q", refined, err, want)
	}
}

func TestTheCriteriaOfAnItemThatNeedsRefinementMayBeTakenAway(t *testing.T) {
	content := titleAlone(toRefine) + "\n## Acceptance criteria\n\n- [ ] One\n"
	project := read(t, treeWithBacklog(treeToRefine(content)))

	changed, err := project.Change(storyPath, []byte(content), records.SetSection("acceptance_criteria", ""))

	if err != nil || strings.TrimSpace(string(changed)) != strings.TrimSpace(titleAlone(toRefine)) {
		t.Errorf("Change() = %q, %v, want no section", changed, err)
	}
}

func TestTheMarkOfTheRefinementCountsOnlyWhileTheItemIsOpen(t *testing.T) {
	discarded := strings.Replace(titleAlone(inSixth+toRefine+"discard_reason: b\n"), "pending", "discarded", 1)
	for content, isToRefine := range map[string]bool{titleAlone(inSixth + toRefine): true, discarded: false} {
		project := read(t, treeWithBacklog(treeToRefine(content)))
		checkProblems(t, project, nil)
		if got := project.Iterations[0].Items[0].IsToRefine(); got != isToRefine {
			t.Errorf("IsToRefine() = %v, want %v, for\n%s", got, isToRefine, content)
		}
	}
}
