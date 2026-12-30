package main

import (
	"errors"
	"slices"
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
		{Number: 6, Title: "The records in git", DoneItems: 3, OpenItems: 5,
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

func inZone(t *testing.T, hours int) {
	t.Helper()
	usual := time.Local
	time.Local = time.FixedZone("", hours*60*60)
	t.Cleanup(func() { time.Local = usual })
}

func createdAt(number int, at string) core.BacklogItem {
	return core.BacklogItem{ItemLine: core.ItemLine{Number: number}, CreatedAt: at}
}

func TestTheDayOfTheCreationIsTheLocalOneAndADateWrittenByHandStaysAsItIs(t *testing.T) {
	for _, shown := range []struct {
		hours    int
		at, want string
	}{
		{-3, "2026-12-17T00:44:10.000Z", "2026-12-16"},
		{-3, "2026-12-17T03:00:00.000Z", "2026-12-17"},
		{14, "2026-12-16T09:59:59.999Z", "2026-12-16"},
		{14, "2026-12-16T10:00:00.000Z", "2026-12-17"},
		{-3, "2026-12-16", "2026-12-16"},
		{14, "2026-12-16", "2026-12-16"},
	} {
		inZone(t, shown.hours)
		if got := dayOf(createdAt(1, shown.at)); got != shown.want {
			t.Errorf("the day of %s at %+d hours = %q, want %q", shown.at, shown.hours, got, shown.want)
		}
	}
}

func TestTheBacklogIsSortedByTheInstantOfTheCreationAndADateWithNoTimeIsTheStartOfItsLocalDay(t *testing.T) {
	inZone(t, -3)
	items := []core.BacklogItem{
		createdAt(1, "2026-12-17T03:00:00.001Z"), createdAt(2, "2026-12-17"), createdAt(3, "2026-12-17T02:59:59.000Z"),
		createdAt(4, "2026-12-17T10:00:00+14:00"), createdAt(5, "2026-12-17T02:59:59Z"), createdAt(6, ""),
	}
	var order sortOrder
	if err := order.Set("created"); err != nil {
		t.Fatal(err)
	}

	order.sort(items)

	var got []int
	for _, item := range items {
		got = append(got, item.Number)
	}
	if want := []int{6, 4, 3, 5, 2, 1}; !slices.Equal(got, want) {
		t.Errorf("sorted by created = %v, want %v", got, want)
	}
}

func TestTheBacklogIsATableForEachOpenIterationWithHowManyAreDoneOfTheTotal(t *testing.T) {
	inZone(t, -3)
	backlog := sampleBacklog()
	backlog.Iterations[0].OpenItems = 6
	backlog.Iterations[0].IterationPoints = core.IterationPoints{Points: 21, PointsDone: 12, ItemsWithoutEstimate: 2}
	first := &backlog.Iterations[0].InProgress[0]
	first.StartedOn, first.StartedBy, first.StartedAt = "a-machine-with-a-long-name", "agent 7", "2026-12-17T01:32:10.000Z"
	backlog.Iterations[0].InProgress = append(backlog.Iterations[0].InProgress,
		core.BacklogItem{ItemLine: core.ItemLine{Number: 80, State: "in_progress", Title: "By hand"}, CreatedAt: "2026-12-16"})
	var out strings.Builder

	if err := writeBacklog(&out, backlog, nil, "", nil); err != nil {
		t.Fatal(err)
	}

	want := `# Project feature-a

## Iteration 6: The records in git

3 of 9 done, 12 of 21 points done, 2 items without estimate

| NUMBER | TYPE | PRIORITY | STATUS      | ESTIMATE | CREATED    | TITLE                     | NEEDS |
| ------ | ---- | -------- | ----------- | -------- | ---------- | ------------------------- | ----- |
| 78     | S    | normal   | in progress | 5        | 2026-12-16 | Remote, offline first     |       |
| 80     | S    | normal   | in progress | -        | 2026-12-16 | By hand                   |       |
| 84     | S    | high     | ready       | 1        | 2026-12-14 | Priority and dependencies |       |
| 9      | K    | low      | ready       | 2h       | 2026-12-15 | Worktrees                 |       |
| 83     | S    | high     | waiting     | -        | 2026-12-16 | Skill and decisions       | 84, 9 |
| 85     | S    | normal   | -           | 3        | -          | -                         |       |

**In progress:**

- 78: on a-machine-with-a-long-name, by "agent 7", since 2026-12-16 22:32
- 80: nobody is known to have it

## Iteration 7: Nothing open

1 of 1 done, 0 of 0 points done
`
	if out.String() != want {
		t.Errorf("writeBacklog() printed\n%s\nwant\n%s", out.String(), want)
	}
}

func TestASortedBacklogIsOneTableOfTheOpenIterationsWithWhatIsSaidOfTheItemsBelowIt(t *testing.T) {
	inZone(t, -3)
	backlog := core.Backlog{Project: "feature-a", Problems: []string{"a file to correct"}, Iterations: []core.BacklogIteration{
		{Number: 1, Title: "First", OpenItems: 2, Ready: []core.BacklogItem{{ItemLine: core.ItemLine{Number: 1, State: "ready", Title: "One"}, Iteration: 1}},
			Blocked: []core.BacklogItem{{ItemLine: core.ItemLine{Number: 3, State: "blocked", Title: "Three", Blocked: "No server"}, Iteration: 1, Priority: "low"}}},
		{Number: 2, Title: "Second", OpenItems: 1, InProgress: []core.BacklogItem{
			{ItemLine: core.ItemLine{Number: 2, State: "in_progress", Title: "Two"}, Iteration: 2, Priority: "insane", CreatedAt: "2026-12-16"}}},
		{Number: 3, Title: "Nothing open", DoneItems: 1},
	}}
	var order sortOrder
	if err := order.Set("priority"); err != nil {
		t.Fatal(err)
	}
	var out, empty strings.Builder

	if err := errors.Join(writeBacklog(&out, backlog, order, "", nil), writeBacklog(&empty, core.Backlog{Project: "feature-a", Iterations: backlog.Iterations[2:]}, order, "", nil)); err != nil {
		t.Fatal(err)
	}

	want := `# Project feature-a

| NUMBER | TYPE | ITERATION | PRIORITY | STATUS      | ESTIMATE | CREATED    | TITLE | NEEDS |
| ------ | ---- | --------- | -------- | ----------- | -------- | ---------- | ----- | ----- |
| 2      | S    | 2         | insane   | in progress | -        | 2026-12-16 | Two   |       |
| 1      | S    | 1         | normal   | ready       | -        | -          | One   |       |
| 3      | S    | 1         | low      | blocked     | -        | -          | Three |       |

**In progress:**

- 2: nobody is known to have it

**Blocked:**

- 3: No server

**To correct by hand:**

- a file to correct
`
	if out.String() != want {
		t.Errorf("writeBacklog() sorted by priority printed\n%s\nwant\n%s", out.String(), want)
	}
	if want := "# Project feature-a\n\nThere is no open item in this project.\n"; empty.String() != want {
		t.Errorf("writeBacklog() sorted, with no open item, printed %q, want %q", empty.String(), want)
	}
}

func TestABacklogWithoutOpenIterationsSaysSo(t *testing.T) {
	var out strings.Builder

	if err := writeBacklog(&out, core.Backlog{Project: "feature-a"}, nil, "", nil); err != nil {
		t.Fatal(err)
	}

	if want := "# Project feature-a\n\nThere is no open iteration in this project.\n"; out.String() != want {
		t.Errorf("writeBacklog() printed %q, want %q", out.String(), want)
	}
}

func TestTheBacklogIsSortedByTheColumnsGivenByWhatTheyMeanAndThenByNumber(t *testing.T) {
	inZone(t, -3)
	for given, want := range map[string]string{
		"number":          "9 78 83 84 85",
		"type":            "78 83 84 85 9",
		"type,priority":   "83 84 78 85 9",
		"type,status":     "78 84 83 85 9",
		"priority":        "83 84 78 85 9",
		"status,priority": "78 84 9 83 85",
		"status, number":  "78 9 84 83 85",
		"estimate":        "84 85 78 9 83",
		"created":         "85 84 9 83 78",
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
	for _, given := range []string{"kind", "status,", ""} {
		var order sortOrder
		if err := order.Set(given); err == nil || !strings.Contains(err.Error(), "use number, type, iteration, priority, status, estimate, created, title, needs or tags; with -A, also project") {
			t.Errorf("sorting by %q error = %v, want the accepted names", given, err)
		}
	}
}
