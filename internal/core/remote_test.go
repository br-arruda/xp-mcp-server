package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// Each host is a home of its own, with the same remote.
type hosts struct {
	remote, checkout string
	homes            map[string]string
}

func newHosts(t *testing.T) hosts {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	remote := filepath.Join(t.TempDir(), "records.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	return hosts{remote: remote, checkout: gittest.NewCheckout(t, origin), homes: map[string]string{"here": t.TempDir(), "there": t.TempDir()}}
}

// on answers a workspace as a new command of that host has.
func (h hosts) on(t *testing.T, name string) core.Workspace {
	t.Helper()
	gittest.UseHome(t, h.homes[name])
	t.Setenv("XP_HOST", name)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h.homes[name], ".config"))
	configure(t, fmt.Sprintf("[organizations.acme]\nremote = %q\n", h.remote))
	return openWorkspace(t, h.checkout)
}

func (h hosts) away(t *testing.T) (back func()) {
	t.Helper()
	return gittest.TakeAway(t, h.remote)
}

func checkNotices(t *testing.T, workspace core.Workspace, says ...string) {
	t.Helper()
	remote := workspace.Remote()
	if remote == nil && len(says) > 0 {
		t.Errorf("nothing is said of the remote, want %q", says)
	} else if remote != nil && len(says) == 0 {
		t.Errorf("the notices are %q, want none", remote.Notices)
	}
	for _, part := range says {
		if remote != nil && !strings.Contains(strings.Join(remote.Notices, "\n"), part) {
			t.Errorf("the notices are %q, want %q", remote.Notices, part)
		}
	}
}

func TestTheRecordsOfOneHostArriveInAnotherThatHasNone(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "a")
	checkNotices(t, here)

	there := h.on(t, "there")
	if backlog := readBacklog(t, there); len(backlog.Iterations) != 1 || len(backlog.Iterations[0].Items()) != 1 {
		t.Errorf("ReadBacklog() = %+v, want what the other host wrote", backlog)
	}
	checkNotices(t, there)
}

func TestAProjectThatReachedTheRemoteRightAfterTheLastLookIsFound(t *testing.T) {
	h := newHosts(t)
	checkRefused(t, "ReadBacklog() with an empty remote", errorOf(h.on(t, "here").ReadBacklog("")), "; create one")
	createProject(t, h.on(t, "there"), "sample")

	if backlog := readBacklog(t, h.on(t, "here")); backlog.Project != "sample" {
		t.Errorf("ReadBacklog() = %+v, want the project of the other host", backlog)
	}
}

func TestAProjectNamedByTheVariableOrTheDefaultIsLookedForAgainBeforeItIsRefused(t *testing.T) {
	for name, choose := range map[string]func(*testing.T, core.Workspace, string){
		"the variable": func(t *testing.T, _ core.Workspace, label string) { t.Setenv("XP_PROJECT", label) },
		"the default": func(t *testing.T, here core.Workspace, label string) {
			createProject(t, here, label)
			if _, err := here.UseProject(label); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHosts(t)
			choose(t, h.on(t, "here"), "sample")
			emptied := filepath.Join(t.TempDir(), "records.git")
			gittest.Git(t, "", "init", "--quiet", "--bare", emptied)
			h.remote = emptied
			checkRefused(t, "ReadBacklog() before the project is on the remote", errorOf(h.on(t, "here").ReadBacklog("")), `"sample"`)
			there := h.on(t, "there")
			createProject(t, there, "other")

			checkRefused(t, "ReadBacklog() with only another on the remote", errorOf(h.on(t, "here").ReadBacklog("")), `"sample"`)
			createProject(t, h.on(t, "there"), "sample")

			if backlog := readBacklog(t, h.on(t, "here")); backlog.Project != "sample" {
				t.Errorf("ReadBacklog() = %+v, want the project of the other host", backlog)
			}
		})
	}
}

func TestAProjectThatAnotherCommandIsBringingIsFound(t *testing.T) {
	h := newHosts(t)
	createProject(t, h.on(t, "there"), "sample")
	first, second := h.on(t, "here"), h.on(t, "here")
	fetching := make(chan struct{})
	var once sync.Once
	gittest.BeforeGit(t, "fetch", func(call *standin.Call) standin.Then {
		once.Do(func() {
			close(fetching)
			call.Sleep(time.Second)
		})
		return standin.GoOn
	})
	done := make(chan error, 1)
	go func() { done <- errorOf(first.ReadBacklog("")) }()
	<-fetching

	if backlog := readBacklog(t, second); backlog.Project != "sample" {
		t.Errorf("ReadBacklog() = %+v, want the project that the other command brought", backlog)
	}
	if err := <-done; err != nil {
		t.Errorf("ReadBacklog() of the command that fetched first: %v", err)
	}
}

func TestACallThatChoseBeforeAnotherSettledTheSessionIsOfTheProjectOfTheSession(t *testing.T) {
	read := func(w core.Workspace) (string, error) {
		backlog, err := w.ReadBacklog("")
		return backlog.Project, err
	}
	write := func(w core.Workspace) (string, error) {
		_, err := w.CreateIteration(core.NewIteration{Title: "Any"})
		return w.WroteIn(), err
	}
	for name, c := range map[string]struct {
		act            func(core.Workspace) (string, error)
		variable, want string
	}{
		"a read": {read, "", "beta"}, "a write": {write, "", "beta"},
		"a read with the variable": {read, "alpha", "alpha"}, "a write with the variable": {write, "alpha", "alpha"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHosts(t)
			withDefault := func(label string) core.Workspace {
				here := h.on(t, "here")
				createProject(t, here, label)
				if _, err := here.UseProject(label); err != nil {
					t.Fatal(err)
				}
				return openWorkspace(t, h.checkout)
			}
			var session core.Session
			first := withDefault("alpha").InSession(&session)
			// A project that has to be fetched leaves time between the choice of a write and what the session keeps.
			if err := os.RemoveAll(filepath.Join(gittest.Home(), ".local", "share", "xp", "acme")); err != nil {
				t.Fatal(err)
			}
			h.remote = filepath.Join(t.TempDir(), "records.git")
			gittest.Git(t, "", "init", "--quiet", "--bare", h.remote)
			second := withDefault("beta").InSession(&session)
			createProject(t, h.on(t, "there"), "alpha")
			h.on(t, "here")
			first, err := first.Again("")
			if err != nil {
				t.Fatal(err)
			}
			var overlapped atomic.Bool
			gittest.BeforeGit(t, "fetch", func(*standin.Call) standin.Then {
				if overlapped.CompareAndSwap(false, true) {
					t.Setenv("XP_PROJECT", "")
					if used, err := second.ReadUsedProject(); err != nil || used.Project != "beta" {
						t.Errorf("ReadUsedProject() of the other call = %+v, %v, want beta", used, err)
					}
					t.Setenv("XP_PROJECT", c.variable)
				}
				return standin.GoOn
			})
			t.Setenv("XP_PROJECT", c.variable)

			got, err := c.act(first)

			if err != nil || got != c.want || !overlapped.Load() {
				t.Errorf("it was of the project %q, %v, want %q after the other call (%t)", got, err, c.want, overlapped.Load())
			}
		})
	}
}

func TestACommandThatFindsNoProjectGoesToTheRemoteOnce(t *testing.T) {
	read := func(w core.Workspace) error { return errorOf(w.ReadBacklog("")) }
	start := func(w core.Workspace) error {
		return errorOf(w.ChangeItemStatus(core.StatusChange{Number: "1", Status: "in_progress"}))
	}
	for name, c := range map[string]struct {
		isAway bool
		act    func(core.Workspace) error
	}{"a read": {false, read}, "a start": {false, start}, "a read offline": {true, read}, "a start offline": {true, start}} {
		t.Run(name, func(t *testing.T) {
			h := newHosts(t)
			here := h.on(t, "here")
			if c.isAway {
				h.away(t)
			}
			var looks atomic.Int32
			gittest.BeforeGit(t, "ls-remote", func(*standin.Call) standin.Then {
				looks.Add(1)
				return standin.GoOn
			})

			checkRefused(t, name, c.act(here), "there is no project")

			if looks.Load() != 1 {
				t.Errorf("it asked the remote %d times, want 1", looks.Load())
			}
		})
	}
}

func TestAWriteIsTheFirstCommandOfAHost(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "a")

	if story := createStory(t, h.on(t, "there"), "1", "b"); story.Number != 2 {
		t.Errorf("the story of the other host = %+v, want the number 2", story)
	}
}

func TestAProjectCreatedOnTwoHostsIsOne(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	settings, err := here.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := here.ChangeSettings(core.SettingsChange{LanguageMode: "user", Version: settings.Version}); err != nil {
		t.Fatal(err)
	}

	there := h.on(t, "there")
	createProject(t, there, "sample")

	checkNotices(t, there)
	if settings, err := there.ReadSettings(""); err != nil || settings.Language.Mode != "user" {
		t.Errorf("ReadSettings() = %+v, %v, want the ones of the other host", settings, err)
	}
}

func TestAStoryCreatedOfflineWithANumberThatIsTakenIsAnsweredWithTheNewOne(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	readBacklog(t, h.on(t, "there"))
	createStory(t, h.on(t, "there"), "1", "from there")

	back := h.away(t)
	here = h.on(t, "here")
	if story := createStory(t, here, "1", "offline"); story.Number != 1 {
		t.Errorf("the story created offline = %+v, want the number 1", story)
	}
	checkNotices(t, here, "1 commit waits here to go to the remote: ", "does not appear to be a git repository")
	back()

	here = h.on(t, "here")
	story := createStory(t, here, "1", "online")

	// The one created now had the number 2, which nobody else has.
	if story.Number != 2 || story.Title != "online" {
		t.Errorf("CreateStory() = %+v, want the story as it is after what arrived", story)
	}
	checkNotices(t, here, "your story 1 is now 3, because another host created 1 (project sample; there: commit ")
	if remote := here.Remote(); len(remote.Renumbered) != 1 || remote.Renumbered[0].Changed.SHA == "" || remote.Renumbered[0].Created.SHA == "" || remote.Renumbered[0].Project != "sample" {
		t.Errorf("renumbered = %+v, want the label of the project and the two commits", remote.Renumbered)
	}
	if story := readItem(t, here, "3"); story.Title != "offline" {
		t.Errorf("the story 3 = %+v, want the one created offline", story)
	}
}

func TestWhatWasWrittenIsAnsweredWithItsNewNumber(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	readBacklog(t, h.on(t, "there"))
	createStory(t, h.on(t, "there"), "1", "from there")
	createIteration(t, h.on(t, "there"), "Second from there")

	here = h.on(t, "here")
	if story := createStory(t, here, "1", "from here"); story.Number != 2 || !strings.HasSuffix(story.Path, "S002.md") {
		t.Errorf("CreateStory() = %+v, want it with the number 2", story)
	}
	back := h.away(t)
	here = h.on(t, "here")
	second := createIteration(t, here, "Third")
	back()
	if second.Number != 3 {
		t.Fatalf("CreateIteration() = %+v, want 3", second)
	}
	createIteration(t, h.on(t, "there"), "Third from there")
	here = h.on(t, "here")
	if closed := closeIteration(t, here, core.IterationClosing{Number: "3"}); closed.Number != 4 || closed.Title != "Third" {
		t.Errorf("CloseIteration() = %+v, want the one that was closed, now 4", closed)
	}
	checkNotices(t, here, "your iteration 3 is now 4, because another host created 3")
}

func TestAMoveIsAnsweredWithTheNewNumbersOfTheItemAndOfItsIterations(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	readBacklog(t, h.on(t, "there"))
	back := h.away(t)
	for _, name := range []string{"there", "here"} {
		workspace := h.on(t, name)
		for _, title := range []string{"First", "Second"} {
			createIteration(t, workspace, title+" from "+name)
		}
		createStory(t, workspace, "1", "from "+name)
	}
	back()
	if _, err := h.on(t, "there").Sync(); err != nil {
		t.Fatal(err)
	}

	moved, err := h.on(t, "here").MoveItems(core.ItemMove{Numbers: []string{"1"}, Iteration: "2"})

	want := core.Moved{Project: "sample", Iteration: 4, Moved: []core.MovedItem{{Number: 2, Type: "story", Title: "from here", FromIteration: 3}}}
	if err != nil || !reflect.DeepEqual(moved, want) {
		t.Errorf("MoveItems() = %+v, %v, want %+v", moved, err, want)
	}
}

func TestANumberGivenBeforeTheRecordsArrivedDoesNotChangeTheRecordOfAnotherHost(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	readBacklog(t, h.on(t, "there"))
	createStory(t, h.on(t, "there"), "1", "from there")
	back := h.away(t)
	createStory(t, h.on(t, "here"), "1", "from here")
	back()

	here = h.on(t, "here")
	read := readItem(t, here, "1")
	_, err := here.ChangeItemStatus(core.StatusChange{Number: "1", Status: "in_progress", Version: read.Version})

	checkRefused(t, "ChangeItemStatus()", err, "gave another number to a record of yours, so nothing was changed")
	if story := readItem(t, here, "1"); story.Title != "from there" || story.Status != "pending" {
		t.Errorf("the story 1 = %+v, want it untouched", story)
	}
}

func TestSyncSaysWhatItDidAndFailsWhenItCouldNot(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	if synced, err := here.Sync(); err != nil || strings.Join(synced.Done, "|") != "there was nothing to send and nothing new" {
		t.Errorf("Sync() = %+v, %v", synced, err)
	}
	if synced, err := h.on(t, "there").Sync(); err != nil || strings.Join(synced.Done, "|") != "3 commits arrived from the remote" {
		t.Errorf("Sync() = %+v, %v", synced, err)
	}

	back := h.away(t)
	there := h.on(t, "there")
	createStory(t, there, "1", "a")
	_, err := there.Sync()
	checkRefused(t, "Sync()", err, "1 commit waits here to go to the remote: ")
	back()
	if synced, err := there.Sync(); err != nil || strings.Join(synced.Done, "|") != "1 commit went to the remote" {
		t.Errorf("Sync() = %+v, %v", synced, err)
	}

	configure(t, "")
	_, err = openWorkspace(t, h.checkout).Sync()
	checkRefused(t, "Sync() without a remote", err, "have no remote", "config.toml")
}

func TestAConflictIsSaidByEachCommandAndSolvedBySync(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "a")
	readBacklog(t, h.on(t, "there"))
	back := h.away(t)
	for _, name := range []string{"there", "here"} {
		workspace := h.on(t, name)
		if _, err := workspace.ChangeItem(core.ItemChange{
			Number: "1", Version: readItem(t, workspace, "1").Version, Fields: map[string]any{"title": name},
		}); err != nil {
			t.Fatal(err)
		}
	}
	back()
	readBacklog(t, h.on(t, "there"))

	here = h.on(t, "here")
	createStory(t, here, "1", "goes on")
	checkNotices(t, here, "2 commits wait", "story 1 of sample changed here and on another host", "run xp sync")
	here = h.on(t, "here")
	readBacklog(t, here)
	checkNotices(t, here, "story 1 of sample", "run xp sync")

	synced, err := here.Sync()
	if err != nil || len(synced.Conflicts) != 1 || synced.Conflicts[0] != pathOf("sample/stories/S001.md") {
		t.Fatalf("Sync() = %+v, %v, want the file in conflict", synced, err)
	}
	replaceByHand(t, "sample/stories/S001.md", "<<<<<<< this host\n# here\n=======\n", "")
	replaceByHand(t, "sample/stories/S001.md", ">>>>>>> another host\n", "")
	if synced, err := here.Sync(); err != nil || !strings.Contains(strings.Join(synced.Done, "|"), "the merge was concluded") {
		t.Errorf("Sync() = %+v, %v, want the merge concluded", synced, err)
	}
	if story := readItem(t, here, "1"); story.Title != "there" {
		t.Errorf("the story 1 = %+v, want it as it was solved", story)
	}
}

func TestAWriteThatNamesANumberWhoseChangeWasNotToldIsRefusedOnce(t *testing.T) {
	const ofStory, ofIteration = "your story 1 is now 3, because another host created 1", "your iteration 2 is now 3, because another host created 2"
	version := func(w core.Workspace) string {
		item, _ := w.AsItIsHere().ReadItem(core.ItemName{Number: "1"})
		return item.Version
	}
	for name, test := range map[string]struct {
		write   func(core.Workspace) error
		refused bool
	}{
		"a change of the story": {func(w core.Workspace) error {
			return errorOf(w.ChangeItem(core.ItemChange{Number: "S001", Version: version(w), Fields: map[string]any{"title": "x"}}))
		}, true},
		"a start":    {func(w core.Workspace) error { return errorOf(start(w, "1", version(w), false, "")) }, true},
		"a deletion": {func(w core.Workspace) error { return errorOf(w.DeleteItem(core.ItemName{Number: "1"})) }, true},
		"the text of the story": {func(w core.Workspace) error {
			return errorOf(w.ChangeText(core.TextChange{Number: "1", Append: true, Text: "\n## Notes\n"}))
		}, true},
		"the text of the iteration": {func(w core.Workspace) error {
			return errorOf(w.ChangeText(core.TextChange{Type: "iteration", Number: "2", Append: true, Text: "\n## Notes\n"}))
		}, true},
		"a move of the story": {func(w core.Workspace) error {
			return errorOf(w.MoveItems(core.ItemMove{Numbers: []string{"3", "1"}, Iteration: "backlog"}))
		}, true},
		"a move to the iteration": {func(w core.Workspace) error {
			return errorOf(w.MoveItems(core.ItemMove{Numbers: []string{"3"}, Iteration: "2"}))
		}, true},
		"a closing of the iteration": {func(w core.Workspace) error { return errorOf(w.CloseIteration(core.IterationClosing{Number: "2"})) }, true},
		"a dependency": {func(w core.Workspace) error {
			return errorOf(w.ChangeItem(core.ItemChange{Number: "3", Version: readItem(t, w, "3").Version, Fields: map[string]any{"depends_on": []any{1}}}))
		}, true},
		"a dependency in the file": {func(w core.Workspace) error {
			read := readFile(t, w, "3")
			return errorOf(w.ChangeItemFile(core.FileChange{Number: "3", Read: read.Content, Content: edited(t, read.Content, "status:", "depends_on: [1]\nstatus:")}))
		}, true},
		"a creation in the iteration": {func(w core.Workspace) error {
			return errorOf(w.CreateStory(core.NewItem{Iteration: "it02", Title: "x", AcceptanceCriteria: "x"}))
		}, true},
		"a creation with no such number": {func(w core.Workspace) error {
			return errorOf(w.CreateStory(core.NewItem{Iteration: "1", Title: "x", AcceptanceCriteria: "x"}))
		}, false},
		"a change of another story": {func(w core.Workspace) error {
			return errorOf(w.ChangeText(core.TextChange{Number: "3", Append: true, Text: "\n## Notes\n"}))
		}, false},
		"a reading": {func(w core.Workspace) error { return errorOf(w.ReadItem(core.ItemName{Number: "1"})) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHosts(t)
			here := h.on(t, "here")
			createProject(t, here, "sample")
			createIteration(t, here, "First")
			// On a slow machine, what a command sends or brings by itself may not be done in its 10 seconds.
			for _, name := range []string{"here", "there"} {
				if _, err := h.on(t, name).Sync(); err != nil {
					t.Fatal(err)
				}
			}
			back := h.away(t)
			for _, name := range []string{"there", "here"} {
				workspace := h.on(t, name)
				createStory(t, workspace, "1", "from "+name)
				createIteration(t, workspace, "Second from "+name)
			}
			back()
			createStory(t, h.on(t, "there"), "1", "second from there")
			if _, err := h.on(t, "there").Sync(); err != nil {
				t.Fatal(err)
			}
			// It is as if it was interrupted: it tells nothing.
			if _, err := h.on(t, "here").Sync(); err != nil {
				t.Fatal(err)
			}

			here = h.on(t, "here")
			err := test.write(here)

			if !test.refused {
				if err != nil {
					t.Error(err)
				}
				return
			}
			checkRefused(t, name, err, "gave another number to a record of yours, so nothing was changed")
			checkNotices(t, here, ofStory, ofIteration)
			told(t, here)
			if err := test.write(h.on(t, "here")); err != nil {
				t.Errorf("after it was told: %v", err)
			}
		})
	}
}

func TestANumberThatChangedInOneProjectIsRefusedInNoOther(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	for _, label := range []string{"sample", "other"} {
		createProject(t, here, label)
		if _, err := here.CreateIteration(core.NewIteration{Project: label, Title: "First"}); err != nil {
			t.Fatal(err)
		}
	}
	create := func(host, label string) {
		t.Helper()
		story := core.NewItem{Project: label, Iteration: "1", Title: "from " + host, AcceptanceCriteria: "- [x] It works."}
		if _, err := h.on(t, host).CreateStory(story); err != nil {
			t.Fatal(err)
		}
	}
	create("here", "other")
	if _, err := h.on(t, "there").ReadBacklog("sample"); err != nil {
		t.Fatal(err)
	}
	back := h.away(t)
	create("here", "sample")
	back()
	create("there", "sample")
	if _, err := h.on(t, "here").Sync(); err != nil {
		t.Fatal(err)
	}
	change := func(label string) error {
		return errorOf(h.on(t, "here").ChangeText(core.TextChange{Project: label, Number: "1", Append: true, Text: "\n## More\n"}))
	}

	if err := change("other"); err != nil {
		t.Errorf("a change in a project where no number changed = %v", err)
	}
	checkRefused(t, "a change in the project where it did", change("sample"), "gave another number to a record of yours")
}
