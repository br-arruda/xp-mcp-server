package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const toRefine = "needs_refinement: true\n"

func treeToRefine(content string) map[string]string {
	return map[string]string{storyPath: content}
}

func TestAnItemThatNeedsRefinementMayHaveOnlyATitleAlsoInAnIteration(t *testing.T) {
	project := readWithoutProblems(t, treeWithBacklog(map[string]string{
		storyPath: titleAlone(toRefine), "sample/it06/K081/README.md": titleAlone(toRefine), "sample/it06/B082.md": titleAlone(toRefine), unplannedStory: titleAlone(toRefine),
	}))

	for _, item := range project.Items() {
		if item.Title == "a" && !item.NeedsRefinement {
			t.Errorf("item = %+v, want one that needs refinement", item)
		}
	}
}

func TestTheFieldOfTheRefinementIsWrittenOnlyWhenTrue(t *testing.T) {
	project := read(t, treeWithBacklog(treeToRefine(titleAlone("needs_refinement: false\n")+"\n## Acceptance criteria\n\n- [ ] One\n")))

	checkProblems(t, project, []expected{{storyPath, 4, `the field "needs_refinement" is "false"; write true, or take the field out`}})
}

func TestAnItemIsCreatedWithTheMarkOfTheRefinement(t *testing.T) {
	project := read(t, sampleTree())
	start := "---\ntitle: a\nstatus: pending\nneeds_refinement: true\ncreated_at: " + createdAt + "\nupdated_at: " + createdAt + "\n---\n"

	file, err := project.NewStory(records.NewStory{Iteration: 6, Title: "a", NeedsRefinement: true, CreatedAt: createdAt})
	checkFile(t, file, err, "sample/it06/S075.md", start)
	file, err = project.NewSpike(records.NewSpike{Iteration: 6, Title: "a", NeedsRefinement: true, CreatedAt: createdAt})
	checkFile(t, file, err, "sample/it06/K075/README.md", start)
	file, err = project.NewBug(records.NewBug{Title: "a", NeedsRefinement: true, CreatedAt: createdAt})
	checkFile(t, file, err, "sample/backlog/B075.md", start)
}

func TestTheMarkOfTheRefinementGoesAwayInAnIterationOnlyWithWhatTheItemNeeds(t *testing.T) {
	project := read(t, treeWithBacklog(treeToRefine(titleAlone(toRefine))))
	content := []byte(titleAlone(toRefine))

	_, err := project.Change(storyPath, content, records.RemoveField("needs_refinement"))
	if err == nil || !strings.Contains(err.Error(), `the section "## Acceptance criteria" is missing`) {
		t.Errorf("Change() = %v, want what is missing", err)
	}
	refined, err := project.Change(storyPath, content, records.SetSection("acceptance_criteria", "- One"), records.RemoveField("needs_refinement"))
	if want := titleAlone("") + "\n## Acceptance criteria\n\n- [ ] One\n"; err != nil || string(refined) != want {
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

func TestTheMarkOfTheRefinementRaisesTheModelAndCountsOnlyWhileTheItemIsOpen(t *testing.T) {
	discarded := strings.Replace(titleAlone(toRefine+"discard_reason: b\n"), "pending", "discarded", 1)
	for content, isToRefine := range map[string]bool{titleAlone(toRefine): true, discarded: false} {
		project := read(t, treeWithBacklog(treeToRefine(content)))
		checkProblems(t, project, nil)
		if got := project.Iterations[0].Items[0].IsToRefine(); got != isToRefine || project.Model() != 5 {
			t.Errorf("IsToRefine() = %v in the model %d, want %v in the model 5, for\n%s", got, project.Model(), isToRefine, content)
		}
	}
}
