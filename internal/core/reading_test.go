package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func holdTheLock(t *testing.T) (letGo func()) {
	t.Helper()
	return holdFile(t, "xp-lock")
}

func holdFile(t *testing.T, name string) (letGo func()) {
	t.Helper()
	held, err := os.OpenFile(filepath.Join(repository(), ".git", name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Take(held, lock.Alone); err != nil {
		t.Fatal(err)
	}
	return func() { _ = held.Close() }
}

func TestWhatIsReadToBeWrittenWaitsForTheWriteInCourseAsAWriteDoes(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "As it was committed")
	letGo := holdTheLock(t)
	replaceByHand(t, "sample/stories/S001.md", "As it was committed", "As it is now")
	// What only reads waits for 2 seconds.
	time.AfterFunc(3*time.Second, letGo)
	again, err := workspace.Again()
	if err != nil {
		t.Fatal(err)
	}
	reading := again.AsItIsHere()

	item, err := reading.ReadItem(core.ItemName{Number: "1"})

	if err != nil || item.Title != "As it is now" || len(reading.ReadingNotices()) > 0 {
		t.Errorf("ReadItem() = %q (%v), with the notices %q; want the item as it is after the write, and none", item.Title, err, reading.ReadingNotices())
	}
}

func TestAProjectAndTheCodeOfASpikeWithAnAccentAreReadTheSameWhileAnotherHoldsTheLock(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "The spike")
	writeByHand(t, "sample/spikes/K001/código.py", "print()\n")
	// It commits what was written by hand.
	createStory(t, workspace, "1", "Another")
	createProject(t, workspace, "ação")
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "ação", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.CreateStory(core.NewItem{Project: "ação", Iteration: "1", Title: "The story", AcceptanceCriteria: "- It works."}); err != nil {
		t.Fatal(err)
	}
	projects, err := workspace.ReadProjects()
	if err != nil || len(projects.Projects) != 2 {
		t.Fatalf("ReadProjects() = %+v (%v), want two", projects, err)
	}
	items := map[core.ItemName]core.Item{{Project: "ação", Number: "1"}: {}, {Project: "sample", Number: "1"}: {}}
	for name := range items {
		if items[name], err = workspace.ReadItem(name); err != nil {
			t.Fatal(err)
		}
	}
	if items[core.ItemName{Project: "sample", Number: "1"}].Code == nil {
		t.Fatal("with the lock free the spike has no code")
	}
	defer holdTheLock(t)()
	again, err := workspace.Again()
	if err != nil {
		t.Fatal(err)
	}

	read, err := again.ReadProjects()

	if err != nil || !reflect.DeepEqual(read, projects) {
		t.Errorf("ReadProjects() = %+v (%v), want them as with the lock free, %+v", read, err, projects)
	}
	for name, want := range items {
		if item, err := again.ReadItem(name); err != nil || !reflect.DeepEqual(item, want) {
			t.Errorf("ReadItem(%+v) = %+v (%v), want it as with the lock free, %+v", name, item, err, want)
		}
	}
	if len(again.ReadingNotices()) != 1 {
		t.Errorf("the notices are %q, want one", again.ReadingNotices())
	}
}

func TestAProjectIsCreatedOnlyAfterTheWriteInCourseIsLookedAtForTheRecordsOfAnotherHost(t *testing.T) {
	const record = "feature-a/project.md"
	checkout := underAnotherHost(t, "other.example")
	text := files(t)["acme/repo/"+record]
	git := func(args ...string) {
		gittest.Git(t, repository(), append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	}
	git("rm", "--quiet", "acme/repo/"+record)
	git("commit", "--quiet", "--message", "none yet")
	letGo := holdTheLock(t)
	writeByHand(t, record, text)
	// What only reads waits for 2 seconds.
	time.AfterFunc(3*time.Second, func() {
		git("add", ".")
		git("commit", "--quiet", "--message", "the project of the other host")
		letGo()
	})

	_, err := openWorkspace(t, checkout).CreateProject(core.NewProject{Label: "feature-b"})

	checkRefused(t, "CreateProject(feature-b)", err, refusedUnder("other.example"))
}

// sendUnderAnotherHost has the project feature-a sent by another machine, and the checkout named by an alias of its host.
func sendUnderAnotherHost(t *testing.T, h hosts) {
	t.Helper()
	createProject(t, h.on(t, "there"), "feature-a")
	gittest.Git(t, h.checkout, "remote", "set-url", "origin", "git@other.example:acme/repo.git")
}

func TestAProjectIsCreatedOnlyAfterTheRemoteIsLookedAtAlsoWithAWriteInCourse(t *testing.T) {
	h := newHosts(t)
	sendUnderAnotherHost(t, h)
	here := h.on(t, "here")
	gittest.Git(t, "", "init", "--quiet", repository())
	time.AfterFunc(3*time.Second, holdTheLock(t))

	_, err := here.CreateProject(core.NewProject{Label: "feature-b"})

	checkRefused(t, "CreateProject(feature-b)", err, refusedUnder("other.example"))
}

// holdTheLockFrom has another xp hold the lock from the next git of the command until the wait for it that follows gives up.
func holdTheLockFrom(t *testing.T, command string) {
	t.Helper()
	t.Cleanup(gitstore.GiveUpOnTheLockAfter(50 * time.Millisecond))
	held := make(chan func(), 1)
	var once sync.Once
	gittest.BeforeGit(t, command, func(*standin.Call) standin.Then {
		once.Do(func() { held <- holdTheLock(t) })
		return standin.GoOn
	})
	// After a wait in vain, xp asks where the records are. Of the plays of one git, the last one told comes first.
	gittest.BeforeGit(t, "for-each-ref", func(*standin.Call) standin.Then {
		select {
		case letGo := <-held:
			letGo()
		default:
		}
		return standin.GoOn
	})
}

func TestAProjectIsNotCreatedWhenTheLockKeptTheRemoteFromBeingLookedAt(t *testing.T) {
	for when, command := range map[string]string{"before the remote is asked": "for-each-ref", "while the remote is asked": "fetch"} {
		for _, request := range []core.NewProject{{Label: "feature-b"}, {Label: "feature-b", Separate: true}} {
			t.Run(fmt.Sprintf("%s, separate %v", when, request.Separate), func(t *testing.T) {
				h := newHosts(t)
				sendUnderAnotherHost(t, h)
				here := h.on(t, "here")
				gittest.Git(t, "", "init", "--quiet", repository())
				holdTheLockFrom(t, command)

				_, err := here.CreateProject(request)

				checkRefused(t, "CreateProject(feature-b)", err, "holds the lock of the records in "+repository(), "what was asked was not done after a wait of 50ms", "try again then")
				checkSameFiles(t, map[string]string{})
				_, err = h.on(t, "here").CreateProject(core.NewProject{Label: "feature-b"})
				checkRefused(t, "CreateProject(feature-b) once the lock is free", err, refusedUnder("other.example"))
			})
		}
	}
}

func TestAProjectThatTheLockKeptFromBeingCreatedIsCreatedOnceItIsFreeAndTheRemoteHasNone(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	gittest.Git(t, "", "init", "--quiet", repository())
	holdTheLockFrom(t, "for-each-ref")
	checkRefused(t, "CreateProject(sample)", errorOf(here.CreateProject(core.NewProject{Label: "sample"})), "holds the lock of the records")

	createProject(t, h.on(t, "here"), "sample")

	if backlog := readBacklog(t, h.on(t, "there")); backlog.Project != "sample" {
		t.Errorf("ReadBacklog() on the other host = %+v, want the project created", backlog)
	}
}

func TestAProjectIsNotCreatedBesideOneThatReachedTheRemoteRightAfterTheLastLook(t *testing.T) {
	h := newHosts(t)
	checkRefused(t, "ReadBacklog() with an empty remote", errorOf(h.on(t, "here").ReadBacklog("")), "create one first")
	sendUnderAnotherHost(t, h)

	_, err := h.on(t, "here").CreateProject(core.NewProject{Label: "feature-b"})

	checkRefused(t, "CreateProject(feature-b)", err, refusedUnder("other.example"))
}

func TestAProjectIsNotCreatedBesideOneThatAnotherCommandIsBringing(t *testing.T) {
	h := newHosts(t)
	sendUnderAnotherHost(t, h)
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
	go func() { done <- errorOf(first.ReadProjects()) }()
	<-fetching

	_, err := second.CreateProject(core.NewProject{Label: "feature-b"})

	checkRefused(t, "CreateProject(feature-b)", err, refusedUnder("other.example"))
	if err := <-done; err != nil {
		t.Errorf("ReadProjects() of the command that fetched first: %v", err)
	}
}

func TestAProjectIsNotCreatedWhileAnotherCommandIsStillAtTheRemote(t *testing.T) {
	h := newHosts(t)
	sendUnderAnotherHost(t, h)
	here := h.on(t, "here")
	gittest.Git(t, "", "init", "--quiet", repository())
	restore := gitstore.GiveUpOnTheLockAfter(50 * time.Millisecond)
	letGo := holdFile(t, "xp-network")

	_, err := here.CreateProject(core.NewProject{Label: "feature-b"})

	letGo()
	restore()
	checkRefused(t, "CreateProject(feature-b)", err, "another command of xp is at work with the remote of the records in "+repository(),
		"nothing was done after a wait of 50ms", "try again then")
	checkNotices(t, here)
	checkSameFiles(t, map[string]string{})
	_, err = h.on(t, "here").CreateProject(core.NewProject{Label: "feature-b"})
	checkRefused(t, "CreateProject(feature-b) once the other ended", err, refusedUnder("other.example"))
}

func TestAProjectIsCreatedWhenTheRemoteCannotBeReached(t *testing.T) {
	h := newHosts(t)
	h.away(t)
	for _, label := range []string{"sample", "another"} {
		here := h.on(t, "here")

		createProject(t, here, label)

		checkOneNotice(t, here, "does not appear to be a git repository")
	}
}

func TestAProjectIsCreatedWithNoOtherWaitInThePauseAfterTheRemoteWasSlowToFail(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	var looks atomic.Int32
	gittest.BeforeGit(t, "ls-remote", func(call *standin.Call) standin.Then {
		looks.Add(1)
		// The pause comes after a wait of 1 second.
		call.Sleep(1100 * time.Millisecond)
		return standin.Fail("fatal: the remote hung up\n", 128)(call)
	})
	checkRefused(t, "ReadBacklog()", errorOf(here.ReadBacklog("")), "there is no project")
	here = h.on(t, "here")

	createProject(t, here, "sample")

	checkOneNotice(t, here, "the remote hung up")
	if looks.Load() != 1 {
		t.Errorf("the remote was asked %d times, want only the one before the pause", looks.Load())
	}
}

func checkOneNotice(t *testing.T, workspace core.Workspace, says string) {
	t.Helper()
	checkNotices(t, workspace, says)
	if remote := workspace.Remote(); remote != nil && len(remote.Notices) != 1 {
		t.Errorf("the notices are %q, want one", remote.Notices)
	}
}
