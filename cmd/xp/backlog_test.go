package main

import (
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func sampleBacklog() core.Backlog {
	line := func(number int, state, title string, points int, timeBox string, needs ...int) core.ItemLine {
		return core.ItemLine{Number: number, State: state, Title: title, Points: points, TimeBox: timeBox, Needs: needs}
	}
	return core.Backlog{Project: "feature-a", Next: 78, Iterations: []core.BacklogIteration{
		{Number: 6, Title: "The records in git", DoneItems: 3,
			InProgress: []core.BacklogItem{
				{ItemLine: line(78, "in_progress", "Remote, offline first", 5, ""), CreatedAt: "2026-12-16T10:00:00.000Z"},
			},
			Ready: []core.BacklogItem{
				{ItemLine: line(84, "ready", "Priority and dependencies", 1, ""), Priority: "high", CreatedAt: "2026-12-14T10:00:00.000Z"},
				{ItemLine: line(9, "ready", "Worktrees", 0, "2h"), Type: "spike", Priority: "low", CreatedAt: "2026-12-15"},
			},
			Waiting: []core.BacklogItem{
				{ItemLine: line(83, "waiting", "Skill and decisions", 0, "", 84, 9), Priority: "high", CreatedAt: "2026-12-16T09:00:00.000Z"},
			},
			UnknownStatus: []core.BacklogItem{{ItemLine: line(85, "", "", 3, "")}}},
		{Number: 7, Title: "Nothing open", DoneItems: 1},
	}}
}

func TestTheBacklogIsATableForEachOpenIterationWithHowManyAreDoneOfTheTotal(t *testing.T) {
	at := time.Date(2026, 12, 16, 22, 32, 10, 0, time.Local).UTC().Format(time.RFC3339)
	backlog := sampleBacklog()
	first := &backlog.Iterations[0].InProgress[0]
	first.StartedOn, first.StartedBy, first.StartedAt = "a-machine-with-a-long-name", "agent 7", at
	backlog.Iterations[0].InProgress = append(backlog.Iterations[0].InProgress,
		core.BacklogItem{ItemLine: core.ItemLine{Number: 80, State: "in_progress", Title: "By hand"}, CreatedAt: "2026-12-16"})
	var out strings.Builder

	if err := writeBacklog(&out, backlog, nil); err != nil {
		t.Fatal(err)
	}

	want := `Project feature-a

Iteration 6: The records in git    3 of 9 done

  NUMBER  PRIORITY  STATUS       ESTIMATE  CREATED     TITLE                      NEEDS
  78      normal    in progress  5 points  2026-12-16  Remote, offline first
  80      normal    in progress  -         2026-12-16  By hand
  84      high      ready        1 point   2026-12-14  Priority and dependencies
  9       low       ready        spike 2h  2026-12-15  Worktrees
  83      high      waiting      -         2026-12-16  Skill and decisions        84, 9
  85      normal    -            3 points  -           -

  In progress:
    78  on a-machine-with-a-long-name, by "agent 7", since 2026-12-16 22:32
    80  nobody is known to have it

Iteration 7: Nothing open    1 of 1 done
`
	if out.String() != want {
		t.Errorf("writeBacklog() printed\n%s\nwant\n%s", out.String(), want)
	}
}

func TestABacklogWithoutOpenIterationsSaysSo(t *testing.T) {
	var out strings.Builder

	if err := writeBacklog(&out, core.Backlog{Project: "feature-a"}, nil); err != nil {
		t.Fatal(err)
	}

	if want := "Project feature-a\n\nThere is no open iteration in this project.\n"; out.String() != want {
		t.Errorf("writeBacklog() printed %q, want %q", out.String(), want)
	}
}

func TestTheBacklogIsSortedByTheColumnsGivenByWhatTheyMeanAndThenByNumber(t *testing.T) {
	for given, want := range map[string]string{
		"number":          "9 78 83 84 85",
		"priority":        "83 84 78 85 9",
		"status,priority": "78 84 9 83 85",
		"status, number":  "78 9 84 83 85",
		"estimate":        "84 85 78 9 83",
		"created":         "85 84 9 78 83",
		"title":           "85 84 78 83 9",
		"needs":           "9 78 84 85 83",
	} {
		items := sampleBacklog().Iterations[0].Items()
		var order sortOrder

		if err := order.Set(given); err != nil {
			t.Fatal(err)
		}
		order.sort(items)

		var got []string
		for _, item := range items {
			got = append(got, numbers([]int{item.Number}))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("sorted by %s = %v, want %s", given, got, want)
		}
	}
	for _, given := range []string{"type", "status,", ""} {
		var order sortOrder
		if err := order.Set(given); err == nil || !strings.Contains(err.Error(), "use number, priority, status, estimate, created, title or needs") {
			t.Errorf("sorting by %q error = %v, want the accepted names", given, err)
		}
	}
}
