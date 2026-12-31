package core_test

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func startedAtNight(t *testing.T, path, started string) {
	t.Helper()
	replaceByHand(t, path, "started_at: "+started, "started_at: 2026-12-17T01:32:10.000Z")
}

func start(workspace core.Workspace, number, version string, takeOver bool, by string) (core.Item, error) {
	return workspace.ChangeItemStatus(core.StatusChange{Number: number, Version: version, Status: "in_progress", TakeOver: takeOver, By: by})
}

func TestStartingWhatIsInProgressIsRefusedSayingWhoHasItAndHowToTakeItOver(t *testing.T) {
	inZone(t, -3)
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	startedAtNight(t, "sample/stories/S001.md", changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"}).StartedAt)
	startedAtNight(t, "sample/spikes/K002/README.md", changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "in_progress"}).StartedAt)
	before := files(t)

	// It is refused on the same host as on another.
	for _, host := range []string{"laptop", "desk"} {
		t.Setenv("XP_HOST", host)
		for number, want := range map[string]string{
			"1": `story 1 is already in progress on laptop, by "agent 7", since 2026-12-16 22:32; agree with who has it, ` +
				"or, with the yes of the person, take it over with xp status --take-over 1 in_progress, or with take_over in the tool",
			"2": "spike 2 is already in progress on laptop, since 2026-12-16 22:32; agree with who has it, " +
				"or, with the yes of the person, take it over with xp status --take-over 2 in_progress, or with take_over in the tool",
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
	inZone(t, -3)
	workspace := newProject(t)
	stale := createStory(t, workspace, "1", "Story").Version
	startedAtNight(t, "sample/stories/S001.md", changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "agent 7"}).StartedAt)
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

func TestTheAgentTheWorktreeAndTheBranchThatHaveAnItemAreShownAndGoAwayWhenItIsNoLongerInProgress(t *testing.T) {
	inZone(t, -3)
	first := records.Holder{Agent: "writer: 1", Worktree: "../repo.worktrees/feature-a", Branch: "feat/a"}
	for _, end := range []core.StatusChange{{Status: "pending"}, {Status: "done"}, {Status: "discarded", Reason: "a"}} {
		workspace := newProject(t)
		createStory(t, workspace, "1", "Story")
		started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", By: "ana", Holder: first})
		startedAtNight(t, storyFile[len("acme/repo/"):], started.StartedAt)

		held := readItem(t, workspace, "1")
		items, err := workspace.ReadItems(core.ItemFilter{})
		if err != nil || held.Holder != first || items.Items[0].Holder != first || readBacklog(t, workspace).Iterations[0].InProgress[0].Holder != first {
			t.Errorf("ReadItem() = %+v, ReadItems() = %+v (%v), and the backlog, want each with %+v", held, items, err, first)
		}
		_, err = start(workspace, "1", held.Version, false, "")
		const who = `on laptop, by "ana", agent "writer: 1", worktree "../repo.worktrees/feature-a", branch "feat/a", since 2026-12-16 22:32`
		checkRefused(t, "a second start", err, "story 1 is already in progress "+who+"; agree with who has it")
		second := records.Holder{Branch: "feat/b"}
		taken, err := workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: held.Version, Status: "in_progress", TakeOver: true, Holder: second})
		if err != nil || taken.Holder != second || taken.TakenFrom != who {
			t.Errorf("taken over = %+v (%v), want only %+v, from %s", taken, err, second, who)
		}

		end.Number = "1"
		ended := changeStatus(t, workspace, end)

		if content := files(t)[storyFile]; ended.Holder != (records.Holder{}) || strings.Contains(content, "feat/b") {
			t.Errorf("%s = %+v, in the file\n%s\nwant nobody that has it", end.Status, ended, content)
		}
	}
}

func TestWhoHasAnItemIsGivenOnlyToItsStartAndWithNoPathOfTheMachine(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	version := readItem(t, workspace, "1").Version
	before := files(t)
	for _, path := range []string{"/work/repo", "~/repo", `C:\repo`, "c:/repo", `\\host\repo`} {
		_, err := workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: "in_progress", Holder: records.Holder{Worktree: path}})
		checkRefused(t, "a start in "+path, err, `the argument "worktree" is `+strconv.Quote(path), "a path of this machine alone", "its path relative to the main checkout")
	}
	for name, given := range map[string]records.Holder{"agent": {Agent: "a"}, "worktree": {Worktree: "a"}, "branch": {Branch: "a"}} {
		_, err := workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: "discarded", Reason: "a", Holder: given})
		checkRefused(t, "a discard with "+name, err, `the argument "`+name+`" applies only to the change to in_progress`)
	}
	for range 20 {
		_, err := workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: "discarded", Reason: "a", Holder: records.Holder{Agent: "a", Worktree: "a", Branch: "a"}})
		checkRefused(t, "a discard with all three", err, `the argument "agent"`)
	}
	checkSameFiles(t, before)
	if started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress", Holder: records.Holder{Agent: " \n", Worktree: " a "}}); started.Holder != (records.Holder{Worktree: "a"}) {
		t.Errorf("started = %+v, want only the worktree", started)
	}
}

func TestWhatAPersonPutInProgressByHandIsOfNobodyAndStartsWithNoTakeOver(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	replaceByHand(t, "sample/stories/S001.md", "status: pending", "status: in_progress")

	read, backlog := readItem(t, workspace, "1"), readBacklog(t, workspace)
	if read.Status != "in_progress" || len(read.Problems)+len(backlog.Problems) != 0 || len(backlog.Iterations[0].InProgress) != 1 {
		t.Errorf("ReadItem() = %+v and ReadBacklog() = %+v, want it in progress with no problem", read, backlog)
	}
	started, err := start(workspace, "1", read.Version, false, "ana")
	if err != nil || started.StartedOn != "laptop" || started.StartedBy != "ana" || started.StartedAt == "" || started.TakenFrom != "" {
		t.Errorf("started = %+v (%v), want it started here and taken from nobody", started, err)
	}
}

// Both hosts have a story that was started on the host there, whose clock is ahead, when here could not see it.
func startedThere(t *testing.T) (h hosts, here core.Workspace) {
	t.Helper()
	inZone(t, -3)
	h = newHosts(t)
	here = h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "a")
	// On a slow machine, what a command sends or brings by itself may not be done in its 10 seconds.
	for _, name := range []string{"here", "there"} {
		if _, err := h.on(t, name).Sync(); err != nil {
			t.Fatal(err)
		}
	}
	there := h.on(t, "there")
	startedAtNight(t, "sample/stories/S001.md", changeStatus(t, there, core.StatusChange{Number: "1", Status: "in_progress", By: "ana"}).StartedAt)
	if _, err := there.Sync(); err != nil {
		t.Fatal(err)
	}
	return h, h.on(t, "here")
}

const startedOnThere = `story 1 (project sample) was already started on there, by "ana", at 2026-12-16 22:32; it is not yours: agree with who has it, ` +
	"or, with the yes of the person, take it over with xp status --take-over 1 in_progress, or with take_over in the tool"

func checkStarted(t *testing.T, workspace core.Workspace, want ...string) {
	t.Helper()
	var got []string
	for _, one := range workspace.AlreadyStarted() {
		got = append(got, one.Notice)
	}
	if !slices.Equal(got, want) {
		t.Errorf("what was already started is %q, want %q", got, want)
	}
}

func told(t *testing.T, workspace core.Workspace) {
	t.Helper()
	if err := workspace.Told(); err != nil {
		t.Fatal(err)
	}
}

func TestWhatACommandDidNotTellIsToldByTheNextOnesUntilOneDoes(t *testing.T) {
	h, _ := startedThere(t)
	createStory(t, h.on(t, "there"), "1", "from there")
	back := h.away(t)
	here := h.on(t, "here").AsItIsHere()
	if _, err := start(here, "1", readItem(t, here, "1").Version, false, ""); err != nil {
		t.Fatal(err)
	}
	createStory(t, here, "1", "from here")
	back()
	const number = "your story 2 is now 3, because another host created 2 (project sample; there: commit "
	readBacklog(t, h.on(t, "here"))

	here = h.on(t, "here")
	readBacklog(t, here)
	checkStarted(t, here, startedOnThere)
	checkNotices(t, here, number)

	here = h.on(t, "here")
	synced, err := here.Sync()
	checkStarted(t, here, startedOnThere)
	if err != nil || len(synced.Renumbered) != 1 || !strings.HasPrefix(synced.Done[0], number) {
		t.Errorf("Sync() = %+v (%v), want also the number that changed before", synced, err)
	}

	told(t, here)
	here = h.on(t, "here")
	readBacklog(t, here)
	checkStarted(t, here)
	checkNotices(t, here)
}

func TestTheCommandThatStartsWhatAnotherHostAlreadyStartedIsTheOneThatIsTold(t *testing.T) {
	h, here := startedThere(t)
	gittest.ArrivesAtTheNextCommit(t, h.remote, 2)

	item, err := start(here, "1", readItem(t, here.AsItIsHere(), "1").Version, false, "rui")

	checkStarted(t, here, startedOnThere)
	if err != nil || !here.LostStart(item) || item.StartedOn != "there" || item.StartedBy != "ana" || item.StartedAt != "2026-12-17T01:32:10.000Z" {
		t.Errorf("started = %+v (%v), want the item as the other host has it", item, err)
	}
	answered, err := here.WithNotices(item)
	if want := `{"already_started":[{"project":"sample","type":"story","number":1,"started_on":"there","started_by":"ana","started_at":"2026-12-17T01:32:10.000Z","notice":"story 1 `; err != nil || !strings.HasPrefix(string(answered), want) {
		t.Errorf("WithNotices() = %s (%v), want it to start with %s", answered, err, want)
	}

	told(t, here)
	here = h.on(t, "here")
	taken, err := start(here, "1", readItem(t, here, "1").Version, true, "")
	if err != nil || here.LostStart(taken) || taken.StartedOn != "here" || !strings.HasPrefix(taken.TakenFrom, "on there, ") {
		t.Errorf("taken over = %+v (%v), want it of this host", taken, err)
	}
	checkStarted(t, here)
}

func TestAStartMadeOfflineIsToldAsLostByWhicheverCommandMeetsTheRemote(t *testing.T) {
	for name, meet := range map[string]func(core.Workspace) error{
		"a reading":         func(w core.Workspace) error { return errorOf(w.ReadBacklog("")) },
		"a synchronization": func(w core.Workspace) error { return errorOf(w.Sync()) },
	} {
		t.Run(name, func(t *testing.T) {
			h, here := startedThere(t)
			back := h.away(t)
			item, err := start(here, "1", readItem(t, here.AsItIsHere(), "1").Version, false, "")
			if err != nil || here.LostStart(item) || item.StartedOn != "here" {
				t.Errorf("started offline = %+v (%v), want it of this host", item, err)
			}
			back()
			here = h.on(t, "here")

			if err := meet(here); err != nil {
				t.Fatal(err)
			}

			checkStarted(t, here, startedOnThere)
		})
	}
}

func TestATakeOverThatWasLostSaysNotThatTheItemWasTaken(t *testing.T) {
	h, here := startedThere(t)
	if _, err := here.Sync(); err != nil {
		t.Fatal(err)
	}
	there := h.on(t, "there")
	if _, err := start(there, "1", readItem(t, there, "1").Version, true, "ana"); err != nil {
		t.Fatal(err)
	}
	gittest.ArrivesAtTheNextCommit(t, h.remote, 1)
	here = h.on(t, "here").AsItIsHere()

	item, err := start(here, "1", readItem(t, here, "1").Version, true, "")

	if err != nil || !here.LostStart(item) || item.TakenFrom != "" || item.StartedOn != "there" {
		t.Errorf("taken over = %+v (%v), want it told as lost and not as taken", item, err)
	}
}

func TestWhatIsInProgressOnAnotherHostIsNeverTheNextItem(t *testing.T) {
	workspace := newProject(t)
	for _, title := range []string{"a", "b", "c"} {
		createStory(t, workspace, "1", title)
	}
	next := func(host string, want int) {
		t.Helper()
		t.Setenv("XP_HOST", host)
		if got := readBacklog(t, workspace).Next; got != want {
			t.Errorf("next on %s = %d, want %d", host, got, want)
		}
	}
	changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"})
	next("laptop", 1)
	next("desk", 2)
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "in_progress"})
	next("desk", 3)
	next("laptop", 1)
	next("tower", 2)
	replaceByHand(t, "sample/stories/S002.md", "status: pending", "status: in_progress")
	next("tower", 2)
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	next("tower", 0)
}

func TestTheNoticeOfALostStartOffersNoTakeOverOfWhatIsConcluded(t *testing.T) {
	for where, notice := range map[string]string{
		"there": "; it is discarded there, so there is nothing to take over",
		"here":  "; it is discarded here, so tell who started it there",
	} {
		t.Run(where, func(t *testing.T) {
			h, here := startedThere(t)
			back := h.away(t)
			if _, err := start(here, "1", readItem(t, here.AsItIsHere(), "1").Version, false, ""); err != nil {
				t.Fatal(err)
			}
			changeStatus(t, h.on(t, where), core.StatusChange{Number: "1", Status: "discarded", Reason: "a"})
			back()
			if _, err := h.on(t, "there").Sync(); err != nil {
				t.Fatal(err)
			}
			here = h.on(t, "here")

			if _, err := here.Sync(); err != nil {
				t.Fatal(err)
			}

			checkStarted(t, here, `story 1 (project sample) was already started on there, by "ana", at 2026-12-16 22:32`+notice)
			if item := readItem(t, here, "1"); item.Status != "discarded" || item.StartedBy != "ana" {
				t.Errorf("ReadItem() = %+v, want it discarded, with the start of the other host", item)
			}
		})
	}
}

func TestAStartThatWasLostInOneProjectIsNotOfTheItemWithTheSameNumberInAnother(t *testing.T) {
	h, here := startedThere(t)
	back := h.away(t)
	if _, err := start(here, "1", readItem(t, here.AsItIsHere(), "1").Version, false, ""); err != nil {
		t.Fatal(err)
	}
	createProject(t, here, "other")
	_, withoutIteration := here.CreateIteration(core.NewIteration{Project: "other", Title: "First"})
	other, err := here.CreateStory(core.NewItem{Project: "other", Iteration: "1", Title: "b", AcceptanceCriteria: "- [x] b"})
	if err != nil || withoutIteration != nil {
		t.Fatal(err, withoutIteration)
	}
	back()
	here = h.on(t, "here")

	done, err := here.ChangeItemStatus(core.StatusChange{Project: "other", Number: "1", Version: other.Version, Status: "done", Decisions: "none", Result: "It is kept."})

	checkStarted(t, here, startedOnThere)
	if err != nil || done.Status != "done" || here.LostStart(done) {
		t.Errorf("the change of story 1 of another project = %+v (%v), want it done and not taken for a start that was lost", done, err)
	}
}

func TestWhatWasDiscardedOrDeletedThereWithNoStartIsToldToTheHostThatStartedIt(t *testing.T) {
	for became, end := range map[string]func(core.Workspace) error{
		"discarded": func(w core.Workspace) error {
			item, err := w.ReadItem(core.ItemName{Number: "1"})
			return errors.Join(err, errorOf(w.ChangeItemStatus(core.StatusChange{Number: "1", Version: item.Version, Status: "discarded", Reason: "a"})))
		},
		"deleted": func(w core.Workspace) error { return errorOf(w.DeleteItem(core.ItemName{Number: "1"})) },
	} {
		t.Run(became, func(t *testing.T) {
			h := newHosts(t)
			here := h.on(t, "here")
			createProject(t, here, "sample")
			createIteration(t, here, "First")
			createStory(t, here, "1", "a")
			readBacklog(t, h.on(t, "there"))
			back := h.away(t)
			here = h.on(t, "here")
			if _, err := start(here, "1", readItem(t, here.AsItIsHere(), "1").Version, false, ""); err != nil {
				t.Fatal(err)
			}
			back()
			if err := end(h.on(t, "there")); err != nil {
				t.Fatal(err)
			}
			here = h.on(t, "here")

			if _, err := here.Sync(); err != nil {
				t.Fatal(err)
			}

			checkStarted(t, here, "story 1 (project sample) was already changed on another host when it was started here; it is "+became+" there, so there is nothing to take over")
		})
	}
}

func TestAConclusionStaysOverWhatWasDoneMeanwhileOnAnotherHostWhichIsToldOnce(t *testing.T) {
	const notice = "story 1 (project sample) was %s here while another host concluded it; it stays done"
	for name, test := range map[string]struct {
		change core.StatusChange
		says   string
	}{
		"taken over":          {core.StatusChange{Number: "1", Status: "in_progress", TakeOver: true}, fmt.Sprintf(notice, "started")},
		"put back to pending": {core.StatusChange{Number: "1", Status: "pending"}, fmt.Sprintf(notice, "put back to pending")},
	} {
		for _, first := range []string{"the conclusion", "the other change"} {
			t.Run(name+" after "+first, func(t *testing.T) {
				h, here := startedThere(t)
				h.homes["elsewhere"] = t.TempDir()
				if _, err := here.Sync(); err != nil {
					t.Fatal(err)
				}
				readBacklog(t, h.on(t, "elsewhere"))
				back := h.away(t)
				changeStatus(t, h.on(t, "there"), core.StatusChange{Number: "1", Status: "done"})
				changeStatus(t, h.on(t, "here"), test.change)
				if _, err := h.on(t, "here").ChangeText(core.TextChange{Number: "1", Append: true, Text: "\n## More\n"}); err != nil {
					t.Fatal(err)
				}
				back()
				want, order := test.says, []string{"here", "elsewhere", "there", "here"}
				if first == "the conclusion" {
					order = []string{"there", "here"}
					if test.change.TakeOver {
						want = `story 1 (project sample) was already started on there, by "ana", at 2026-12-16 22:32; it is done there, so there is nothing to take over`
					}
				}
				// Elsewhere only has what did not stay, and is told nothing.
				heard := map[string][]string{}
				for _, name := range append(order, "elsewhere", "here", "there") {
					workspace := h.on(t, name)
					if _, err := workspace.Sync(); err != nil {
						t.Fatal(err)
					}
					for _, one := range workspace.AlreadyStarted() {
						heard[name] = append(heard[name], one.Notice)
					}
					told(t, workspace)
				}

				if len(heard) != 1 || !slices.Equal(heard["here"], []string{want}) {
					t.Errorf("what was told is %q, want only %q", heard, want)
				}
				for _, name := range []string{"here", "there"} {
					if item := readItem(t, h.on(t, name), "1"); item.Status != "done" || item.StartedBy != "ana" || item.ClosedAt == "" {
						t.Errorf("on %s the story is %+v, want it done", name, item)
					}
				}
			})
		}
	}
}
