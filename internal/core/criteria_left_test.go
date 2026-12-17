package core_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func createItem(t *testing.T, workspace core.Workspace, item core.NewItem) {
	t.Helper()
	create := workspace.CreateStory
	if item.AcceptanceCriteria == "" {
		item.Uncertainties, item.TimeBox, create = "- Does it?", "2h", workspace.CreateSpike
	}
	if _, err := create(item); err != nil {
		t.Fatal(err)
	}
}

// Story 1 holds back 3, the spike 4 and, through 3, 5; story 3 holds back 5; the done 7 holds back nothing.
func newProjectWithCriteria(t *testing.T) core.Workspace {
	t.Helper()
	workspace := newProject(t)
	for _, item := range []core.NewItem{
		{Iteration: "1", Title: "One", AcceptanceCriteria: "- [x] A.\n- B.\n- (client) C."},
		{Iteration: "1", Title: "Two", AcceptanceCriteria: "- D.", Priority: "high"},
		{Iteration: "1", Title: "Three", AcceptanceCriteria: "- E.", DependsOn: []string{"1"}},
		{Iteration: "1", Title: "Four", DependsOn: []string{"1"}},
		{Iteration: "1", Title: "Five", AcceptanceCriteria: "- F.", DependsOn: []string{"3"}},
		{Iteration: "1", Title: "Six", AcceptanceCriteria: "- [x] G."},
		{Iteration: "1", Title: "Seven", AcceptanceCriteria: "- [x] H.", DependsOn: []string{"2"}},
		{Iteration: "2", Title: "Eight", AcceptanceCriteria: "- (client) I.\n- [x] J.", Priority: "high"},
	} {
		createItem(t, workspace, item)
	}
	changeStatus(t, workspace, core.StatusChange{Number: "7", Status: "done"})
	return workspace
}

func inShort(left core.CriteriaLeft) string {
	var lines []string
	for _, item := range left.Items {
		var places []string
		for _, c := range item.NotMet {
			places = append(places, fmt.Sprintf("%d %s %t", c.Place, c.Text, c.IsOfClient))
		}
		lines = append(lines, fmt.Sprintf("%d it%d %d/%d waiting %d: %s", item.Number, item.Iteration, item.Met, item.Total, item.WaitingItems, strings.Join(places, ", ")))
	}
	return strings.Join(lines, "\n")
}

func TestEachIterationInItsOrderHasFirstWhatHoldsOthersBackAndThenThePriority(t *testing.T) {
	workspace := newProjectWithCriteria(t)

	left, err := workspace.ReadCriteriaLeft(core.CriteriaFilter{})

	want := "1 it1 1/3 waiting 3: 2 B. false, 3 C. true\n" +
		"3 it1 0/1 waiting 1: 1 E. false\n" +
		"2 it1 0/1 waiting 0: 1 D. false\n" +
		"5 it1 0/1 waiting 0: 1 F. false\n" +
		"8 it2 1/2 waiting 0: 1 I. true"
	if err != nil || inShort(left) != want || left.Project != "sample" {
		t.Errorf("ReadCriteriaLeft() = %q, %v, want\n%s", inShort(left), err, want)
	}
}

func TestTheCriteriaLeftAreChosen(t *testing.T) {
	workspace := newProjectWithCriteria(t)
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	for _, chosen := range []struct {
		filter core.CriteriaFilter
		want   string
	}{
		{core.CriteriaFilter{Iteration: "2"}, "8 it2 1/2 waiting 0: 1 I. true"},
		{core.CriteriaFilter{Status: "in_progress"}, "3 it1 0/1 waiting 1: 1 E. false"},
		{core.CriteriaFilter{OfClient: true}, "1 it1 1/3 waiting 3: 3 C. true\n8 it2 1/2 waiting 0: 1 I. true"},
		{core.CriteriaFilter{Item: "S005"}, "5 it1 0/1 waiting 0: 1 F. false"},
		{core.CriteriaFilter{Item: "6"}, ""},
	} {
		left, err := workspace.ReadCriteriaLeft(chosen.filter)
		if err != nil || inShort(left) != chosen.want {
			t.Errorf("ReadCriteriaLeft(%+v) = %q, %v, want %q", chosen.filter, inShort(left), err, chosen.want)
		}
	}
	for _, refused := range []struct {
		filter core.CriteriaFilter
		says   string
	}{
		{core.CriteriaFilter{Item: "4"}, "4 is a spike, which has no acceptance criteria"},
		{core.CriteriaFilter{Status: "open"}, `unknown item status "open"`},
		{core.CriteriaFilter{Iteration: "9"}, "iteration 9"},
	} {
		_, err := workspace.ReadCriteriaLeft(refused.filter)
		checkRefused(t, fmt.Sprintf("ReadCriteriaLeft(%+v)", refused.filter), err, refused.says)
	}
}

func TestTheBacklogCountsWhatWaitsForTheValidationOfThePerson(t *testing.T) {
	workspace := newProjectWithCriteria(t)
	if backlog := readBacklog(t, workspace); backlog.WaitingValidations != 2 {
		t.Errorf("ReadBacklog() has %d validations waiting, want 2", backlog.WaitingValidations)
	}
}
