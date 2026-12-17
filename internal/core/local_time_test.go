package core_test

import (
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func inZone(t *testing.T, hours int) {
	t.Helper()
	usual := time.Local
	time.Local = time.FixedZone("", hours*60*60)
	t.Cleanup(func() { time.Local = usual })
}

func TestAnInstantIsShownInTheLocalTimeAndADateWrittenByHandAsItIs(t *testing.T) {
	for _, shown := range []struct {
		hours      int
		text, want string
	}{
		{-3, "2026-12-17T00:44:10.000Z", "2026-12-16 21:44"},
		{-3, "2026-12-17T03:00:00.000Z", "2026-12-17 00:00"},
		{14, "2026-12-16T09:59:59.999Z", "2026-12-16 23:59"},
		{14, "2026-12-16T10:00:00.000Z", "2026-12-17 00:00"},
		{-3, "2026-12-16T23:00:00+14:00", "2026-12-16 06:00"},
		{-3, "2026-12-16", "2026-12-16"},
		{14, "2026-12-16", "2026-12-16"},
		{14, "", ""},
	} {
		inZone(t, shown.hours)
		if got := core.LocalTime(shown.text); got != shown.want {
			t.Errorf("LocalTime(%q) at %+d hours = %q, want %q", shown.text, shown.hours, got, shown.want)
		}
	}
}

func TestARefusalSaysTheDateInTheLocalTime(t *testing.T) {
	inZone(t, -3)
	workspace := newProject(t)
	for range 4 {
		createStory(t, workspace, "1", "Story")
	}
	const atNight, local = "2026-12-17T01:32:10.000Z", "2026-12-16 22:32"
	done := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	replaceByHand(t, "sample/it01/S001.md", "closed_at: "+done.ClosedAt, "closed_at: "+atNight)
	pending := readItem(t, workspace, "2")
	replaceByHand(t, "sample/it01/S002.md", "updated_at: "+pending.UpdatedAt, "updated_at: "+atNight)
	deleted := deleteItem(t, workspace, "3")
	replaceByHand(t, "sample/it01/S003.md", "deleted_at: "+deleted.DeletedAt, "deleted_at: "+atNight)

	checkRefused(t, "a change of a done story", errorOf(workspace.ChangeItemStatus(core.StatusChange{
		Number: "1", Version: readItem(t, workspace, "1").Version, Status: "pending"})), "story 1 is done since "+local+";")
	checkRefused(t, "the status it has", errorOf(workspace.ChangeItemStatus(core.StatusChange{
		Number: "2", Version: readItem(t, workspace, "2").Version, Status: "pending"})), "story 2 is already pending since "+local)
	checkRefused(t, "a second deletion", errorOf(workspace.DeleteItem(core.ItemName{Number: "3"})), "story 3 is already deleted since "+local)

	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "4", Status: "discarded", Reason: "Obsolete"})
	deleteItem(t, workspace, "4")
	closed := closeIteration(t, workspace, core.IterationClosing{Number: "1"})
	replaceByHand(t, "sample/it01/iteration.md", "closed_at: "+closed.ClosedAt, "closed_at: "+atNight)

	checkRefused(t, "a second closing", errorOf(workspace.CloseIteration(core.IterationClosing{Number: "1"})), "iteration 1 is closed since "+local+";")
	checkRefused(t, "a recovery into a finished iteration", errorOf(workspace.RecoverItem(core.ItemRecovery{Number: "4", Status: "discarded"})),
		"iteration 1 closed as finished on "+local+";")
	read, saved := readFolder(t, workspace, "")
	saved["it01/iteration.md"] = strings.Replace(saved["it01/iteration.md"], "title: First", "title: Other", 1)
	checkRefused(t, "another title", errorOf(workspace.ChangeFolder(read, recordsIn(t, workspace, read, filesOf(saved)))), "iteration 1 is closed since "+local+",")
}
