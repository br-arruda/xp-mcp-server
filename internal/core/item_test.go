package core_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAStoryAndASpikeAreCreatedPendingAtTheEndOfTheirIterationWithTheNextNumber(t *testing.T) {
	workspace := newProject(t)

	story, storyErr := workspace.CreateStory(core.NewItem{
		Iteration: "1", Title: "Retry: an upload", AcceptanceCriteria: "- One\n- Two", Points: 3, Tags: []string{"uploads"}, Origin: "a person",
	})
	spike, spikeErr := workspace.CreateSpike(core.NewItem{Iteration: "it01", Title: "Is it fast?", Uncertainties: "It may not be.", TimeBox: "2h"})

	if storyErr != nil || spikeErr != nil {
		t.Fatalf("errors = %v and %v", storyErr, spikeErr)
	}
	wantStory := core.Item{
		Number: 1, Type: "story", Iteration: 1, Title: "Retry: an upload", Status: "pending", Points: 3, Tags: []string{"uploads"},
		Origin: "a person", AcceptanceCriteria: "- [ ] One\n- [ ] Two", CreatedAt: story.CreatedAt, UpdatedAt: story.CreatedAt,
		Project: "sample", Path: pathOf("sample/stories/S001.md"), Version: story.Version,
	}
	wantSpike := core.Item{
		Number: 2, Type: "spike", Iteration: 1, Title: "Is it fast?", Status: "pending", TimeBox: "2h",
		Uncertainties: "It may not be.", CreatedAt: spike.CreatedAt, UpdatedAt: spike.CreatedAt,
		Project: "sample", Path: pathOf("sample/spikes/K002/README.md"), Version: spike.Version,
	}
	if !reflect.DeepEqual(fieldsOf(story), wantStory) || !reflect.DeepEqual(fieldsOf(spike), wantSpike) {
		t.Errorf("created =\n%+v\n%+v\nwant\n%+v\n%+v", story, spike, wantStory, wantSpike)
	}
	if _, err := time.Parse(time.RFC3339, story.CreatedAt); err != nil || len(story.Version) != 16 {
		t.Errorf("created at %q (%v) with the version %q, want a date and a version", story.CreatedAt, err, story.Version)
	}
	for _, name := range []string{"1", "001", "S001"} {
		if read := readItem(t, workspace, name); !reflect.DeepEqual(read, story) {
			t.Errorf("ReadItem(%s) = %+v, want %+v", name, read, story)
		}
	}
	if log := lastCommits(t, "2"); log != "sample it01: K002 created\nsample it01: S001 created\n" {
		t.Errorf("log = %q", log)
	}
}

func TestTheNumberOfADeletedItemIsNotGivenAgain(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "2", "Deleted")
	deleteItem(t, workspace, "1")

	if next := createSpike(t, workspace, "1", "Next"); next.Number != 2 {
		t.Errorf("the next number = %d, want 2", next.Number)
	}
}

func TestAnItemThatBreaksARuleIsNotCreated(t *testing.T) {
	workspace := newProject(t)
	closeIteration(t, workspace, core.IterationClosing{Number: "2"})
	before := files(t)
	valid := core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "a", Uncertainties: "a", TimeBox: "2h"}
	with := func(change func(*core.NewItem)) core.NewItem {
		item := valid
		change(&item)
		return item
	}
	for says, story := range map[string]core.NewItem{
		`the story is missing the field "title"`:               with(func(i *core.NewItem) { i.Title = "" }),
		`the story is missing the field "acceptance_criteria"`: with(func(i *core.NewItem) { i.AcceptanceCriteria = "" }),
		"write 1, 2, 3, 5, 8, 13 or 21":                        with(func(i *core.NewItem) { i.Points = 4 }),
		"heading of level 2":                                   with(func(i *core.NewItem) { i.AcceptanceCriteria = "a\n## b" }),
		`iteration 7 does not exist in project "sample"`:       with(func(i *core.NewItem) { i.Iteration = "7" }),
		"a story, spike or bug goes only to an open iteration": with(func(i *core.NewItem) { i.Iteration = "2" }),
		`the story is missing the field "iteration"`:           with(func(i *core.NewItem) { i.Iteration, i.Priority = "", "insane" }),
		`"S001" is not the number of an iteration`:             with(func(i *core.NewItem) { i.Iteration = "S001" }),
	} {
		checkRefused(t, "CreateStory()", errorOf(workspace.CreateStory(story)), says)
	}
	for says, spike := range map[string]core.NewItem{
		`the spike is missing the field "uncertainties"`: with(func(i *core.NewItem) { i.Uncertainties = "" }),
		`the spike is missing the field "time_box"`:      with(func(i *core.NewItem) { i.TimeBox = "" }),
	} {
		checkRefused(t, "CreateSpike()", errorOf(workspace.CreateSpike(spike)), says)
	}
	checkSameFiles(t, before)
}

func TestAnItemIsNamedByANumberAndByTheTypeItHas(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	for says, name := range map[string]core.ItemName{
		"1 is a story, not a spike":                                  {Number: "1", Type: "spike"},
		"2 is a spike, not a story":                                  {Number: "S002"},
		`story, spike or bug 7 does not exist in project "sample"`:   {Number: "7"},
		`"story" is not the number of a story, spike or bug; give a`: {Number: "story"},
		`"it01" is not the number of a story, spike or bug`:          {Number: "it01"},
	} {
		checkRefused(t, "ReadItem()", errorOf(workspace.ReadItem(name)), says)
	}
	checkRefused(t, "DeleteItem()", errorOf(workspace.DeleteItem(core.ItemName{Number: "1", Type: "spike"})), "1 is a story, not a spike")
	if _, err := workspace.ReadItem(core.ItemName{Number: "K002", Type: "spike"}); err != nil {
		t.Errorf("ReadItem(K002) of type spike error = %v", err)
	}
}

func TestAChangeTouchesOnlyWhatIsGivenAndAnEmptyFieldIsTakenAway(t *testing.T) {
	workspace := newProject(t)
	created, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "One", Points: 3, Tags: []string{"uploads"}})
	if err != nil {
		t.Fatal(err)
	}

	changed, err := workspace.ChangeItem(core.ItemChange{Number: "1", Version: created.Version, Fields: map[string]any{
		"title": "b", "acceptance_criteria": "Two\n\n### More\n", "points": float64(5), "tags": nil, "origin": "a person",
	}})

	want := fieldsOf(created)
	want.Title, want.AcceptanceCriteria, want.Points, want.Tags, want.Origin = "b", "- [ ] Two\n\n  ### More", 5, nil, "a person"
	want.UpdatedAt, want.Version = changed.UpdatedAt, changed.Version
	if err != nil || !reflect.DeepEqual(fieldsOf(changed), want) || changed.Version == created.Version {
		t.Errorf("ChangeItem() = %+v, %v, want %+v with another version", changed, err, want)
	}
	if read := readItem(t, workspace, "1"); !reflect.DeepEqual(read, changed) {
		t.Errorf("ReadItem() = %+v, want %+v", read, changed)
	}
	if log := lastCommits(t, "1"); log != "sample it01: S001 acceptance criteria, origin, points, tags, title changed\n" {
		t.Errorf("log = %q", log)
	}
}

func TestAChangeThatBreaksARuleIsRefusedAndChangesNothing(t *testing.T) {
	workspace := newProject(t)
	story := createStory(t, workspace, "1", "Story")
	spike := createSpike(t, workspace, "1", "Spike")
	before := files(t)
	for _, refused := range []struct {
		item  core.Item
		field string
		value any
		says  string
	}{
		{story, "title", "", `has no title`},
		{story, "points", 4, "13 or 21"},
		{story, "points", "2h", "13 or 21"},
		{story, "points", 2.5, "13 or 21"},
		{story, "acceptance_criteria", "", `"## Acceptance criteria" is empty`},
		{story, "acceptance_criteria", []any{"a"}, `"acceptance_criteria" must be one text or number`},
		{story, "time_box", "2h", `the field "time_box" of a story is not changed here`},
		{story, "status", "done", "the fields that are: title, acceptance_criteria, points, priority, depends_on, needs_refinement, blocked, tags, origin, decisions, result"},
		{story, "type", "spike", `the field "type" of a story is not changed here`},
		{story, "started_by", "me", `the field "started_by" of a story is not changed here`},
		{spike, "time_box", "", `"time_box" is missing`},
		{spike, "uncertainties", "", `"## Uncertainties" is empty`},
		{spike, "code", "spike/probe", `the field "code" is "spike/probe"; write the branch and the commit, such as spike/probe@1a2b3c4`},
		{spike, "code", "spike/probe@HEAD", "such as spike/probe@1a2b3c4"},
		{story, "code", "spike/probe@1a2b3c4", `the field "code" of a story is not changed here`},
		{spike, "findings", "It does.", `the field "findings" of a spike is not changed here`},
	} {
		_, err := workspace.ChangeItem(core.ItemChange{
			Number: fmt.Sprint(refused.item.Number), Version: refused.item.Version, Fields: map[string]any{refused.field: refused.value},
		})
		checkRefused(t, "ChangeItem() of "+refused.field, err, refused.says)
	}
	checkRefused(t, "ChangeItem()", errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: story.Version})), "give at least one field")
	checkSameFiles(t, before)
}

func TestAWriteFromAStaleVersionIsRefusedWithTheItemAsItIsNowAndChangesNothing(t *testing.T) {
	workspace := newProject(t)
	stale := createStory(t, workspace, "1", "Story").Version
	createStory(t, workspace, "1", "Other")
	replaceByHand(t, "sample/stories/S001.md", "# Story", "# By hand")
	before := files(t)
	current, err := json.Marshal(readItem(t, workspace, "1"))
	if err != nil {
		t.Fatal(err)
	}
	want := "story 1 changed since version " + stale + " was read, and nothing was changed; merge your change into the story as it is now, " +
		"below, and try again with its version:\n" + string(current)

	for call, err := range map[string]error{
		"ChangeItem":       errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: stale, Fields: map[string]any{"title": "b"}})),
		"ChangeItemStatus": errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: stale, Status: "in_progress"})),
	} {
		if err == nil || err.Error() != want {
			t.Errorf("%s() error = %v, want %q", call, err, want)
		}
	}
	checkSameFiles(t, before)
}

func TestTheStatusOfAnItemKeepsWhoStartedItAndWhenAndItsClosing(t *testing.T) {
	workspace := newProject(t)
	created := createStory(t, workspace, "1", "Story")

	started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent: 7"})
	want := created
	want.Repositories = []string{here}
	want.Status, want.StartedOn, want.StartedBy, want.StartedAt, want.UpdatedAt, want.Version = "in_progress", "laptop", "agent: 7", started.UpdatedAt, started.UpdatedAt, started.Version
	if !reflect.DeepEqual(started, want) || started.StartedAt == "" {
		t.Errorf("started = %+v, want %+v", started, want)
	}
	if content := files(t)["projects/sample/stories/S001.md"]; !strings.Contains(content, "\nstarted_at: "+started.StartedAt+"\nstarted_on: laptop\nstarted_by: 'agent: 7'\n") {
		t.Errorf("the file is\n%s\nwant when, where and by whom it was started", content)
	}
	returned := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "pending"})
	if content := files(t)["projects/sample/stories/S001.md"]; strings.Contains(content, "started_") {
		t.Errorf("the file of what went back to pending is\n%s\nwant no start", content)
	}
	if returned.StartedAt != "" || returned.StartedOn != "" || returned.StartedBy != "" || returned.Status != "pending" {
		t.Errorf("returned to pending = %+v, want no start", returned)
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 8"})
	done := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done", By: "agent 9"})
	if done.StartedBy != "agent 8" || done.StartedAt == "" || done.ClosedAt == "" || done.ClosedAt != done.UpdatedAt {
		t.Errorf("done = %+v, want it closed, and started by agent 8", done)
	}
	if done.StartedOn != "" {
		t.Errorf("done = %+v, want the host only of what is in progress", done)
	}
	if read := readItem(t, workspace, "1"); !reflect.DeepEqual(read, done) {
		t.Errorf("ReadItem() = %+v, want %+v", read, done)
	}
}

func TestADiscardKeepsItsReasonAndASpikeIsConcludedWithItsFindings(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")

	discarded := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "Replaced by 3"})
	concluded := changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done", Findings: "It does.\n\n- twice\n"})

	if discarded.Status != "discarded" || discarded.DiscardReason != "Replaced by 3" || discarded.ClosedAt == "" {
		t.Errorf("discarded = %+v, want its reason and its date", discarded)
	}
	if concluded.Status != "done" || concluded.Findings != "It does.\n\n- twice" || concluded.Uncertainties != "- Does it?" || concluded.ClosedAt == "" {
		t.Errorf("concluded = %+v, want its findings and its date", concluded)
	}
}

func TestWhichStatusChangesAreAllowed(t *testing.T) {
	workspace := newProject(t)
	for title, status := range map[string]string{"a": "pending", "b": "in_progress", "c": "done", "d": "discarded"} {
		for _, to := range []string{"pending", "in_progress", "done", "discarded"} {
			number := fmt.Sprint(createStory(t, workspace, "1", title).Number)
			reasons := map[string]string{"discarded": "Obsolete"}
			if status != "pending" {
				changeStatus(t, workspace, core.StatusChange{Number: number, Status: status, Reason: reasons[status]})
			}
			change := core.StatusChange{Number: number, Version: readItem(t, workspace, number).Version, Status: to, Reason: reasons[to]}
			if to == "done" {
				change.Decisions, change.Result = "none", "It is kept."
			}
			_, err := workspace.ChangeItemStatus(change)
			switch {
			case status == "done" || status == "discarded":
				checkRefused(t, status+" to "+to, err, "story "+number+" is "+status+" since ", "never changes again")
			case status == to:
				checkRefused(t, status+" to "+to, err, "story "+number+" is already "+strings.ReplaceAll(status, "_", " "), " since ")
			case err != nil:
				t.Errorf("%s to %s error = %v, want it allowed", status, to, err)
			}
		}
	}
}

func TestAStatusChangeWithoutWhatItNeedsOrWithWhatItDoesNotIsRefused(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"})
	before := files(t)
	for says, change := range map[string]core.StatusChange{
		`discarding a story needs the argument "reason"`:                                     {Number: "1", Status: "discarded"},
		`the argument "reason" applies only to a discard`:                                    {Number: "1", Status: "done", Reason: "a"},
		`concluding a spike needs the argument "findings"`:                                   {Number: "2", Status: "done"},
		`the argument "findings" applies only to concluding a spike or a bug`:                {Number: "1", Status: "done", Findings: "a"},
		`the argument "code" applies only to concluding a spike`:                             {Number: "1", Status: "done", Code: "a@1a2b3c4"},
		`unknown story status "deleted"; use one of "pending", "in_progress", "done", "disc`: {Number: "1", Status: "deleted"},
		`by "agent 7"`: {Number: "1", Status: "in_progress"},
	} {
		checkRefused(t, "ChangeItemStatus()", errorOf(workspace.ChangeItemStatus(change)), says)
	}
	checkSameFiles(t, before)
}

func TestADoneOrDiscardedItemIsNeverChanged(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Done")
	done := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	want := "story 1 is done since " + core.LocalTime(done.ClosedAt) + "; a done or discarded story never changes again"
	checkRefused(t, "ChangeItem()", errorOf(workspace.ChangeItem(core.ItemChange{Number: "1", Version: done.Version, Fields: map[string]any{"title": "b"}})), want)
	checkRefused(t, "MoveItems()", errorOf(workspace.MoveItems(core.ItemMove{Numbers: []string{"1"}})), want)
}

func TestAFieldThatXPDoesNotHaveIsShownWithWhatToCorrectAndStaysInItsFile(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createStory(t, workspace, "1", "Another")
	replaceByHand(t, "sample/stories/S001.md", "\nstatus: ", "\ntheme: Access Control\nstatus: ")
	before := files(t)[storyFile]

	shown := readItem(t, workspace, "1")
	_, err := changeFields(workspace, t, "1", map[string]any{"title": "Changed"})
	_, other := changeFields(workspace, t, "2", map[string]any{"title": "Changed"})

	says := []string{pathOf("sample/stories/S001.md"), `a story has no field "theme"; correct its name or remove it`}
	checkRefused(t, "ChangeItem()", err, says...)
	if len(shown.Problems) != 1 || !strings.Contains(shown.Problems[0], says[1]) || len(shown.Tags) != 0 {
		t.Errorf("ReadItem() = %+v, want the field as its one problem, and no tag from it", shown)
	}
	if after := files(t)[storyFile]; other != nil || after != before {
		t.Errorf("the change of the other item: %v, and the file is\n%s\nwant it as it was\n%s", other, after, before)
	}
}

func TestABrokenRecordIsShownWithWhatToCorrectAndWritingToItIsRefused(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Broken")
	createStory(t, workspace, "1", "Other")
	replaceByHand(t, "sample/stories/S001.md", "status: pending", "status: waiting")
	problem := pathOf("sample/stories/S001.md") + `:2: the field "status" is "waiting"; write pending, in_progress, done, discarded or deleted`

	broken := readItem(t, workspace, "1")
	backlog := readBacklog(t, workspace)
	text := readText(t, workspace, core.ItemName{Number: "1"})

	if broken.Title != "Broken" || !reflect.DeepEqual(broken.Problems, []string{problem}) {
		t.Errorf("ReadItem() = %+v, want it with the problem %q", broken, problem)
	}
	if len(backlog.Iterations[0].Items()) != 2 || !reflect.DeepEqual(backlog.Problems, []string{problem}) || !strings.Contains(text.Text, "It works.") {
		t.Errorf("ReadBacklog() = %+v, want both stories and the problem", backlog)
	}
	before := files(t)
	for call, err := range map[string]error{
		"ChangeItemStatus": errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: broken.Version, Status: "done"})),
		"DeleteItem":       errorOf(workspace.DeleteItem(core.ItemName{Number: "1"})),
		"ChangeText":       errorOf(workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "a"})),
		"CloseIteration":   errorOf(workspace.CloseIteration(core.IterationClosing{Number: "1"})),
	} {
		checkRefused(t, call, err, "corrected by hand first:\n"+problem)
	}
	checkSameFiles(t, before)
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	if status := strings.Count(lastCommits(t, "9"), "changed by hand"); status != 0 {
		t.Error("the broken record was committed, want it to wait for its correction")
	}
	replaceByHand(t, "sample/stories/S001.md", "status: waiting", "status: in_progress")
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	if log := lastCommits(t, "2"); log != "sample it01: S001 done\nsample it01: S001 changed by hand\n" {
		t.Errorf("log = %q, want the correction and then the change", log)
	}
}

func TestANumberInTwoFilesIsNotWritten(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "First")
	writeByHand(t, "sample/bugs/B001.md", strings.Replace(files(t)[storyFile], "## Acceptance criteria", "## Evidence", 1))

	read := readItem(t, workspace, "1")

	if len(read.Problems) != 1 || !strings.Contains(read.Problems[0], "the number 1 is also the number of") {
		t.Errorf("ReadItem() = %+v, want it with the repeated number", read)
	}
	checkRefused(t, "DeleteItem()", errorOf(workspace.DeleteItem(core.ItemName{Number: "1"})), "the number 1 is also the number of")
}

func TestARecordWhoseNameIsWrongIsPointedAtWhenItIsNotFound(t *testing.T) {
	workspace := newProject(t)
	writeByHand(t, "sample/stories/S66.md", "a")

	checkRefused(t, "ReadItem()", errorOf(workspace.ReadItem(core.ItemName{Number: "66"})), "story, spike or bug 66 does not exist", "could not be read, and the backlog says which")
	if problems := readBacklog(t, workspace).Problems; len(problems) != 1 || !strings.Contains(problems[0], "rename it to S066.md") {
		t.Errorf("problems = %v, want the name to correct", problems)
	}
}

func TestTheVersionOfAnItemDoesNotCountItsProject(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Same")
	was := readItem(t, workspace, "1")

	renameByHand(t, "sample", "renamed")
	now := readItem(t, workspace, "1")

	if was.Project != "sample" || now.Project != "renamed" || was.Version != now.Version {
		t.Errorf("the versions are %q in %q and %q in %q, want one version", was.Version, was.Project, now.Version, now.Project)
	}
}

func TestTheRepositoriesOfAnItemStayThroughEveryWrite(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	const list = "repositories:\n  - git.example.com/acme/shop # the page\n  - git.example.com/acme/api\n"
	replaceByHand(t, "sample/stories/S001.md", "status: pending\n", "status: pending\n"+list)

	if _, err := changeFields(workspace, t, "1", map[string]any{"title": "Changed", "priority": "high"}); err != nil {
		t.Fatal(err)
	}
	moveItem(t, workspace, core.ItemMove{Numbers: []string{"1"}, Iteration: "2"})
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})

	if got := readItem(t, workspace, "1").Repositories; !slices.Equal(got, []string{"git.example.com/acme/shop", "git.example.com/acme/api"}) {
		t.Errorf("repositories = %q, want the two of the file", got)
	}
	if !strings.Contains(files(t)[storyFile], list) {
		t.Errorf("the file is\n%s\nwant the list as it was", files(t)[storyFile])
	}
}
