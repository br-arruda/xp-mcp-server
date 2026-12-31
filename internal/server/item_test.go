package server_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestReadItemReturnsTheWholeItemNamedByItsNumberInAnyOfItsForms(t *testing.T) {
	session := newSession(t)
	var created core.Item
	callTool(t, session, "create_spike", map[string]any{"iteration": 1, "title": "Whole", "uncertainties": "Is it read?", "time_box": "1h"}, &created)
	for _, number := range []any{2, "2", "K002"} {
		if read := readItem(t, session, number); !reflect.DeepEqual(read, created) {
			t.Errorf("read_item %v returned %+v, want %+v", number, read, created)
		}
	}
}

func TestARecordBrokenByHandIsAnsweredWithWhatToCorrect(t *testing.T) {
	session := newSession(t)
	path := readItem(t, session, 1).Path
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(content), "status: pending", "status: waiting", 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	read := readItem(t, session, 1)
	var backlog core.Backlog
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	refusal := callToolError(t, session, "change_item_status", map[string]any{"number": 1, "version": read.Version, "status": "done"})

	if len(read.Problems) != 1 || !strings.HasPrefix(read.Problems[0], path+":") || !reflect.DeepEqual(backlog.Problems, read.Problems) ||
		len(backlog.Iterations[0].Items()) != 1 {
		t.Errorf("read_item returned %+v and read_backlog %+v, want both with the problem of %s", read, backlog, path)
	}
	if !strings.Contains(refusal, "corrected by hand first") {
		t.Errorf("change_item_status error = %q, want what to correct first", refusal)
	}
}

func TestChangeItemChangesOnlyWhatIsGivenAndAnswersTheItemWithItsNewVersion(t *testing.T) {
	session := newSession(t)
	var created, changed core.Item
	callTool(t, session, "create_story", map[string]any{
		"iteration": 1, "title": "Before", "acceptance_criteria": "- [x] It works.", "points": 3, "tags": []string{"storage"},
	}, &created)

	callTool(t, session, "change_item", map[string]any{
		"number": 2, "version": created.Version, "title": "After", "points": 5, "origin": "Review", "tags": []string{},
	}, &changed)

	want := created
	want.Title, want.Points, want.Origin, want.Tags = "After", 5, "Review", nil
	want.UpdatedAt, want.Version = changed.UpdatedAt, changed.Version
	if changed.Version == created.Version || !reflect.DeepEqual(changed, want) || !reflect.DeepEqual(readItem(t, session, 2), changed) {
		t.Errorf("change_item returned %+v, want %+v with a new version", changed, want)
	}
	callTool(t, session, "change_item", map[string]any{"number": 2, "version": changed.Version, "points": 0}, &struct{}{})
	changed = readItem(t, session, 2)
	if changed.Points != 0 || changed.AcceptanceCriteria != "- [x] It works." {
		t.Errorf("change_item with no points returned %+v, want them taken away", changed)
	}
	refused := callToolError(t, session, "change_item", map[string]any{"number": 2, "version": changed.Version, "time_box": "2h"})
	if !strings.Contains(refused, `the field "time_box" of a story is not changed here`) {
		t.Errorf("change_item with a time box for a story error = %q", refused)
	}
}

func TestAChangeWithAStaleVersionIsRefusedAnsweringTheCurrentItemWithItsVersion(t *testing.T) {
	session := newSession(t)
	seen := readItem(t, session, 1)
	callTool(t, session, "change_item", map[string]any{"number": 1, "version": seen.Version, "points": 2}, &struct{}{})
	current := readItem(t, session, 1)

	for tool, arguments := range map[string]map[string]any{
		"change_item":        {"number": 1, "version": seen.Version, "title": "Lost"},
		"change_item_status": {"number": 1, "version": seen.Version, "status": "in_progress"},
	} {
		refusal := callToolError(t, session, tool, arguments)
		_, carried, _ := strings.Cut(refusal, "\n")
		var answered core.Item
		if err := json.Unmarshal([]byte(carried), &answered); err != nil || !reflect.DeepEqual(answered, current) ||
			!strings.Contains(refusal, "story 1 changed since version "+seen.Version+" was read") {
			t.Errorf("%s with a stale version error = %q, want it with the current story %+v", tool, refusal, current)
		}
	}
	if now := readItem(t, session, 1); !reflect.DeepEqual(now, current) {
		t.Errorf("read_item returned %+v, want the story as it was, %+v", now, current)
	}
}

func changeStatus(t *testing.T, session *mcp.ClientSession, number int, arguments map[string]any) core.Item {
	t.Helper()
	if arguments["status"] == "done" {
		outcome := map[string]any{"decisions": "none", "result": "It is kept."}
		maps.Copy(outcome, arguments)
		arguments = outcome
	}
	arguments["number"], arguments["version"] = number, readItem(t, session, number).Version
	var changed core.Item
	callTool(t, session, "change_item_status", arguments, &changed)
	return changed
}

func TestTheAgentTheWorktreeAndTheBranchAreGivenToTheStartAndAnswered(t *testing.T) {
	session := newSession(t)
	given := map[string]any{"agent": "writer", "worktree": "feature-a", "branch": "feat/a"}
	arguments := map[string]any{"status": "in_progress"}
	maps.Copy(arguments, given)

	changeStatus(t, session, 1, arguments)

	var item map[string]any
	var backlog struct {
		Iterations []struct {
			InProgress []map[string]any `json:"in_progress"`
		}
	}
	callTool(t, session, "read_item", map[string]any{"number": 1}, &item)
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	for name, want := range given {
		if item[name] != want || backlog.Iterations[0].InProgress[0][name] != want {
			t.Errorf("read_item answered %v and read_backlog %+v, want the %s %q in both", item, backlog, name, want)
		}
	}
}

func TestTheRepositoryWhereTheWorkStartsIsGivenToTheStartOrSaidToBeMissing(t *testing.T) {
	session := newSession(t)

	missing := changeStatus(t, session, 1, map[string]any{"status": "in_progress", "worktree": "feature-a"})
	if len(missing.Repositories) != 0 || !strings.Contains(missing.Warning, `start it again with "repository"`) {
		t.Errorf("a start in a worktree that git does not know = %+v, want no repository, and what to give", missing)
	}
	changeStatus(t, session, 1, map[string]any{"status": "pending"})
	given := changeStatus(t, session, 1, map[string]any{"status": "in_progress", "worktree": "feature-a", "repository": "example.com/acme/infra"})
	if !slices.Equal(given.Repositories, []string{"example.com/acme/infra"}) || given.Warning != "" {
		t.Errorf("a start in the repository of the call = %+v, want that one", given)
	}
}

func TestChangeItemStatusReturnsTheItemAsItIsAndWhoStartedItIsShown(t *testing.T) {
	session := newSession(t)

	started := changeStatus(t, session, 1, map[string]any{"status": "in_progress", "by": "agent 7"})
	var backlog core.Backlog
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	again := callToolError(t, session, "change_item_status", map[string]any{"number": 1, "version": started.Version, "status": "in_progress"})
	taken := changeStatus(t, session, 1, map[string]any{"status": "in_progress", "take_over": true, "by": "agent 8"})
	if taken.StartedBy != "agent 8" || !strings.HasPrefix(taken.TakenFrom, `on laptop, by "agent 7", since `) {
		t.Errorf("a take over = %+v, want it of agent 8 and taken from agent 7", taken)
	}
	discarded := changeStatus(t, session, 1, map[string]any{"status": "discarded", "reason": "Replaced by story 2"})
	reopened := callToolError(t, session, "change_item_status", map[string]any{"number": 1, "version": discarded.Version, "status": "pending"})

	if started.Status != "in_progress" || started.StartedBy != "agent 7" || started.StartedAt == "" || backlog.Iterations[0].Items()[0].StartedBy != "agent 7" {
		t.Errorf("started = %+v and backlog = %+v, want it started by agent 7", started, backlog)
	}
	if want := `story 1 is already in progress on laptop, by "agent 7", since `; !strings.Contains(again, want) || !strings.Contains(again, "with take_over in the tool") {
		t.Errorf("a second start error = %q, want one containing %q", again, want)
	}
	if discarded.Status != "discarded" || discarded.DiscardReason != "Replaced by story 2" || discarded.ClosedAt == "" ||
		!reflect.DeepEqual(readItem(t, session, 1), discarded) {
		t.Errorf("discarded = %+v, want its reason and its date", discarded)
	}
	if want := "story 1 is discarded since " + core.LocalTime(discarded.ClosedAt); !strings.Contains(reopened, want) || !strings.Contains(reopened, "never changes again") {
		t.Errorf("a change of a discarded story error = %q, want one containing %q", reopened, want)
	}
}

func TestASpikeIsConcludedWithItsFindings(t *testing.T) {
	session := newSession(t)
	callTool(t, session, "create_spike", map[string]any{"iteration": 1, "title": "Spike", "uncertainties": "Does it?", "time_box": "30min"}, &struct{}{})

	done := changeStatus(t, session, 2, map[string]any{"status": "done", "findings": "It does.\n\n- twice"})

	if done.Status != "done" || done.Findings != "It does.\n\n- twice" || done.Uncertainties != "Does it?" || !reflect.DeepEqual(readItem(t, session, 2), done) {
		t.Errorf("change_item_status returned %+v, want it done with its findings", done)
	}
}

func TestChangeItemIterationMovesAPendingItemAndReadBacklogShowsItThere(t *testing.T) {
	session := newSession(t)
	callTool(t, session, "create_iteration", map[string]any{"title": "Second"}, &struct{}{})
	for iteration, title := range []string{"", "Two", "Three"} {
		if title != "" {
			callTool(t, session, "create_story", map[string]any{"iteration": iteration, "title": title, "acceptance_criteria": "- [x] It works."}, &struct{}{})
		}
	}

	callTool(t, session, "change_item_iteration", map[string]any{"numbers": []int{1}, "iteration": 2}, &struct{}{})
	var backlog core.Backlog
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	var order []string
	for _, iteration := range backlog.Iterations {
		for _, listed := range iteration.Items() {
			order = append(order, fmt.Sprint(iteration.Number, ":", listed.Number))
		}
	}
	if got := strings.Join(order, " "); got != "1:2 2:1 2:3" {
		t.Errorf("read_backlog after the move listed %q", got)
	}
}

func TestChangeItemIterationMovesManyItemsOrNone(t *testing.T) {
	session := newSession(t)
	callTool(t, session, "create_iteration", map[string]any{"title": "Second"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{"title": "Two", "acceptance_criteria": "- It works."}, &struct{}{})
	callTool(t, session, "create_bug", map[string]any{"title": "Three"}, &struct{}{})

	refusal := callToolError(t, session, "change_item_iteration", map[string]any{"numbers": []any{2, "9", 3}, "iteration": 2})
	if !strings.HasPrefix(refusal, "nothing was moved:\nstory, spike or bug 9 does not exist") || !strings.Contains(refusal, "\nbug 3 cannot go to iteration 2 without evidence") {
		t.Errorf("change_item_iteration error = %q, want each that cannot move and why", refusal)
	}
	if none := callToolError(t, session, "change_item_iteration", map[string]any{"numbers": []int{}, "iteration": 2}); none != `a move needs the argument "numbers"` {
		t.Errorf("change_item_iteration of nothing error = %q", none)
	}

	for want, arguments := range map[string]map[string]any{
		`{"project":"feature-a","moved":[{"number":1,"type":"story","title":"Only","from_iteration":1}]}`: {"numbers": []int{1}, "iteration": "backlog"},
		`{"project":"feature-a","iteration":2,"moved":[{"number":2,"type":"story","title":"Two"}]}`:       {"numbers": []int{2}, "iteration": 2},
	} {
		checkAnswer(t, session, arguments, want)
	}
	checkAnswer(t, session, map[string]any{"numbers": []int{2, 1}, "iteration": 2},
		`{"project":"feature-a","iteration":2,"moved":[{"number":1,"type":"story","title":"Only"}],"already_there":[{"number":2,"type":"story","title":"Two"}]}`)
}

func checkAnswer(t *testing.T, session *mcp.ClientSession, arguments map[string]any, want string) {
	t.Helper()
	var got, wanted map[string]any
	callTool(t, session, "change_item_iteration", arguments, &got)
	if err := json.Unmarshal([]byte(want), &wanted); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wanted) {
		t.Errorf("change_item_iteration %v answered %v, want %s", arguments, got, want)
	}
}
