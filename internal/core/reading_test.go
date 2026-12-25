package core_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
)

func holdTheLock(t *testing.T) (letGo func()) {
	t.Helper()
	held, err := os.OpenFile(filepath.Join(repository(), ".git", "xp-lock"), os.O_RDWR, 0o600)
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
	replaceByHand(t, "sample/it01/S001.md", "As it was committed", "As it is now")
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
	writeByHand(t, "sample/it01/K001/código.py", "print()\n")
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

func TestAProjectIsCreatedOnlyAfterTheRemoteIsLookedAtAlsoWithAWriteInCourse(t *testing.T) {
	h := newHosts(t)
	createProject(t, h.on(t, "there"), "feature-a")
	gittest.Git(t, h.checkout, "remote", "set-url", "origin", "git@other.example:acme/repo.git")
	here := h.on(t, "here")
	gittest.Git(t, "", "init", "--quiet", repository())
	gittest.WriteFile(t, filepath.Join(repository(), ".git", "xp-lock"), "")
	time.AfterFunc(3*time.Second, holdTheLock(t))

	_, err := here.CreateProject(core.NewProject{Label: "feature-b"})

	checkRefused(t, "CreateProject(feature-b)", err, refusedUnder("other.example"))
}
