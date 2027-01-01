package core_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func mayBeTwo() string {
	return `project "feature-a", in ` + pathOf("feature-a/project.md") + `, belongs to example.com/acme/repo, and the origin of this repository is other.example/acme/repo, ` +
		`where xp created "feature-b" without those records. Ask the person whether they are one repository, as when a host is an SSH alias. If they are, it has two backlogs, ` +
		`which xp cannot join: the person chooses the project to go on with, and what only the other has is written in it again. On each machine where origin has another host than ` +
		`that project, give origin, with git remote set-url, an address with the host of the project, or keep it and correct the host where that project.md, ` +
		`or an item of the project, names the repository. After a change of origin, restart the assistant that is open, because its server keeps the origin that it found. If they are not, there is nothing to do`
}

// secondBacklogs answers how many times the answer of a command says that there may be two.
func secondBacklogs(t *testing.T, workspace core.Workspace) (times int) {
	t.Helper()
	if remote := workspace.Remote(); remote != nil {
		for _, notice := range remote.Notices {
			if notice == mayBeTwo() {
				times++
			} else if strings.Contains(notice, "belongs to") {
				t.Errorf("the notice is %q, want %q", notice, mayBeTwo())
			}
		}
	}
	return times
}

func checkSecondBacklogs(t *testing.T, workspace core.Workspace, want int) {
	t.Helper()
	if times := secondBacklogs(t, workspace); times != want {
		t.Errorf("the answer says %d times that there may be two backlogs, want %d; the remote is %+v", times, want, workspace.Remote())
	}
}

// createdOffline has feature-b created here with no network, while the remote has feature-a, of the other host.
func createdOffline(t *testing.T, request core.NewProject) (h hosts, back func()) {
	t.Helper()
	h = newHosts(t)
	sendUnderAnotherHost(t, h)
	back = h.away(t)
	here := h.on(t, "here")
	if _, err := here.CreateProject(request); err != nil {
		t.Fatal(err)
	}
	checkOneNotice(t, here, "does not appear to be a git repository")
	told(t, here)
	return h, back
}

func TestACreationThatBringsAnotherBacklogSaysThatThereMayBeTwo(t *testing.T) {
	h := newHosts(t)
	sendUnderAnotherHost(t, h)
	here := h.on(t, "here")
	gittest.AwayUntilTheNextCommit(t, h.remote)

	createProject(t, here, "feature-b")

	checkSecondBacklogs(t, here, 1)
	told(t, here)
	here = h.on(t, "here")
	readBacklog(t, here)
	checkSecondBacklogs(t, here, 0)
}

func TestABacklogThatArrivesAfterTheCreationIsToldUntilACommandGivesItsAnswer(t *testing.T) {
	for name, act := range map[string]func(*testing.T, core.Workspace){
		"a reading": func(t *testing.T, w core.Workspace) { readBacklog(t, w) },
		"a write":   func(t *testing.T, w core.Workspace) { createIteration(t, w, "First") },
	} {
		t.Run(name, func(t *testing.T) {
			h, back := createdOffline(t, core.NewProject{Label: "feature-b"})
			back()

			for _, isGiven := range []bool{false, true} {
				here := h.on(t, "here")
				act(t, here)
				checkSecondBacklogs(t, here, 1)
				if isGiven {
					told(t, here)
				}
			}

			here := h.on(t, "here")
			act(t, here)
			checkSecondBacklogs(t, here, 0)
		})
	}
}

func TestASyncThatBringsAnotherBacklogSaysThatThereMayBeTwo(t *testing.T) {
	h, back := createdOffline(t, core.NewProject{Label: "feature-b"})
	back()
	here := h.on(t, "here")

	synced, err := here.Sync()

	if err != nil || !slices.Contains(synced.Done, mayBeTwo()) {
		t.Errorf("Sync() = %q, %v, want also %q", synced.Done, err, mayBeTwo())
	}
	told(t, here)
	here = h.on(t, "here")
	readBacklog(t, here)
	checkSecondBacklogs(t, here, 0)
}

func TestWhoSaidThatTheRepositoryIsASeparateOneIsNotToldOfTheOther(t *testing.T) {
	h, back := createdOffline(t, core.NewProject{Label: "feature-b", Separate: true})
	back()

	here := h.on(t, "here")
	readBacklog(t, here)
	checkSecondBacklogs(t, here, 0)

	createProject(t, here, "feature-c")
	checkNotices(t, here)
}

func TestAProjectCreatedBeforeASeparateOneOnTheSameMachineIsNotToldOfIt(t *testing.T) {
	checkout := underAnotherHost(t, "other.example")
	if _, err := openWorkspace(t, checkout).CreateProject(core.NewProject{Label: "feature-b", Separate: true}); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, checkout, "remote", "set-url", "origin", origin)
	clearDefault(t, openWorkspace(t, checkout))
	first := openWorkspace(t, checkout)

	readBacklog(t, first)

	checkNotices(t, first)
}

func TestAMachineThatOnlyReceivedTheTwoBacklogsIsNotToldOfThem(t *testing.T) {
	h := newHosts(t)
	createProject(t, h.on(t, "there"), "feature-a")
	here := h.on(t, "here")
	createProject(t, here, "feature-a")
	gittest.Git(t, h.checkout, "remote", "set-url", "origin", "git@other.example:acme/repo.git")
	if _, err := h.on(t, "there").CreateProject(core.NewProject{Label: "feature-b", Separate: true}); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, h.checkout, "remote", "set-url", "origin", origin)
	here = h.on(t, "here")

	synced, err := here.Sync()

	if err != nil || !slices.Equal(synced.Done, []string{"1 commit arrived from the remote"}) {
		t.Errorf("Sync() = %q, %v, want only that the other project arrived", synced.Done, err)
	}
	readBacklog(t, here)
	checkNotices(t, here)
}

func TestACreationThatWasRefusedIsNotSaidToHaveCreatedTheProject(t *testing.T) {
	h := newHosts(t)
	createProject(t, h.on(t, "there"), "earlier")
	here := h.on(t, "here")
	readBacklog(t, here)
	gittest.Git(t, repository(), "checkout", "--quiet", "--detach")
	_, err := here.CreateProject(core.NewProject{Label: "sample"})
	checkRefused(t, "CreateProject(sample)", err, "is not on a branch")
	gittest.Git(t, repository(), "switch", "--quiet", "-")
	createProject(t, h.on(t, "there"), "sample")
	gittest.Git(t, h.checkout, "remote", "set-url", "origin", "git@other.example:acme/repo.git")
	if _, err := h.on(t, "there").CreateProject(core.NewProject{Label: "feature-a", Separate: true}); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, h.checkout, "remote", "set-url", "origin", origin)

	synced, err := h.on(t, "here").Sync()

	if err != nil || !slices.Equal(synced.Done, []string{"2 commits arrived from the remote"}) {
		t.Errorf("Sync() = %q, %v, want only that the two projects arrived", synced.Done, err)
	}
}
