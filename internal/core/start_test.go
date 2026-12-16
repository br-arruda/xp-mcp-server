package core_test

import (
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// The person is three hours behind UTC.
func inAnotherZone(t *testing.T) {
	t.Helper()
	usual := time.Local
	time.Local = time.FixedZone("", -3*60*60)
	t.Cleanup(func() { time.Local = usual })
}

func startedAtNight(t *testing.T, path, started string) {
	t.Helper()
	replaceByHand(t, path, "started_at: "+started, "started_at: 2026-12-17T01:32:10.000Z")
}

func start(workspace core.Workspace, number, version string, takeOver bool, by string) (core.Item, error) {
	return workspace.ChangeItemStatus(core.StatusChange{Number: number, Version: version, Status: "in_progress", TakeOver: takeOver, By: by})
}

func TestStartingWhatIsInProgressIsRefusedSayingWhoHasItAndHowToTakeItOver(t *testing.T) {
	inAnotherZone(t)
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	startedAtNight(t, "sample/it01/S001.md", changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"}).StartedAt)
	startedAtNight(t, "sample/it01/K002/README.md", changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"}).StartedAt)
	before := files(t)

	// It is refused on the same host as on another.
	for _, host := range []string{"laptop", "desk"} {
		t.Setenv("XP_HOST", host)
		for number, want := range map[string]string{
			"1": `story 1 is already in progress on laptop, by "agent 7", since 2026-12-16 22:32; agree with who has it, ` +
				"or take it over with xp status --take-over 1 in_progress, or with take_over in the tool",
			"2": "spike 2 is already in progress on laptop, since 2026-12-16 22:32; agree with who has it, " +
				"or take it over with xp status --take-over 2 in_progress, or with take_over in the tool",
		} {
			_, err := start(workspace, number, readItem(t, workspace, number).Version, false, "")
			if err == nil || err.Error() != want {
				t.Errorf("a second start on %s error = %v, want %q", host, err, want)
			}
		}
	}
	checkSameFiles(t, before)
}

func TestTakingAnItemOverRewritesItsStartAndSaysFromWhom(t *testing.T) {
	inAnotherZone(t)
	workspace := newProject(t)
	stale := createStory(t, workspace, "1", "Story").Version
	startedAtNight(t, "sample/it01/S001.md", changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"}).StartedAt)
	t.Setenv("XP_HOST", "desk")

	_, refused := start(workspace, "1", stale, true, "")
	taken, err := start(workspace, "1", readItem(t, workspace, "1").Version, true, "")

	checkRefused(t, "a take over from a stale version", refused, "story 1 changed since version "+stale)
	if want := `on laptop, by "agent 7", since 2026-12-16 22:32`; err != nil || taken.TakenFrom != want {
		t.Errorf("taken over = %+v (%v), want it taken from %q", taken, err, want)
	}
	now := readItem(t, workspace, "1")
	if now.StartedOn != "desk" || now.StartedBy != "" || now.StartedAt != now.UpdatedAt || now.TakenFrom != "" || now.Version != taken.Version {
		t.Errorf("ReadItem() = %+v, want only the new start", now)
	}
	_, err = workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: now.Version, Status: "done", TakeOver: true})
	checkRefused(t, "a conclusion that takes over", err, `the argument "take_over" applies only to the change to in_progress`)
}

func TestWhatAPersonPutInProgressByHandIsOfNobodyAndStartsWithNoTakeOver(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	replaceByHand(t, "sample/it01/S001.md", "status: pending", "status: in_progress")

	read, backlog := readItem(t, workspace, "1"), readBacklog(t, workspace)
	if read.Status != "in_progress" || len(read.Problems)+len(backlog.Problems) != 0 || len(backlog.Iterations[0].InProgress) != 1 {
		t.Errorf("ReadItem() = %+v and ReadBacklog() = %+v, want it in progress with no problem", read, backlog)
	}
	started, err := start(workspace, "1", read.Version, false, "ana")
	if err != nil || started.StartedOn != "laptop" || started.StartedBy != "ana" || started.StartedAt == "" || started.TakenFrom != "" {
		t.Errorf("started = %+v (%v), want it started here and taken from nobody", started, err)
	}
}
