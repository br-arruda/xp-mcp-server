package gitstore_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// remoteWithRecordsOn answers a remote whose only and default branch is the one given, and the host that sent it the
// records: a project with an iteration and the stories 1 and 2.
func remoteWithRecordsOn(t *testing.T, branch string) (remote string, there host) {
	t.Helper()
	remote = emptyRemoteThatNames(t, branch)
	return remote, sendsRecordsOn(t, remote, branch)
}

// sendsRecordsOn answers a host that keeps its records on the branch given, after it sent them to the remote.
func sendsRecordsOn(t *testing.T, remote, branch string) (there host) {
	t.Helper()
	there = newHost(t, remote)
	mustWrite(t, there.Store, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, there.Store, "create iteration", "sample/iterations/01.md", "---\nstatus: open\n---\n# a\n")
	mustWrite(t, there.Store, "create story", story, before)
	mustWrite(t, there.Store, "create story", "sample/stories/S002.md", titled("b"))
	if branch != "main" {
		there.git(t, "branch", "--move", branch)
	}
	there.mustExchange(t)
	return there
}

func emptyRemoteThatNames(t *testing.T, branch string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "records.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", "--initial-branch="+branch, remote)
	return remote
}

// preparedBeforeTheRemote answers a host whose records were created with no remote, and have only the commits of the
// preparation, which then has the remote written in its configuration.
func preparedBeforeTheRemote(t *testing.T, remote string) host {
	t.Helper()
	root := filepath.Join(t.TempDir(), "records")
	if _, err := gitstore.New(root, "acme/repo", "").Prepare(); err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	return host{gitstore.New(root, "acme/repo", remote), root}
}

func branchesOf(t *testing.T, repository string) []string {
	t.Helper()
	return strings.Fields(gittest.Git(t, repository, "for-each-ref", "--format=%(refname:short)", "refs/heads"))
}

func checkBranches(t *testing.T, here host, remote string, want ...string) {
	t.Helper()
	if got := branchesOf(t, remote); !slices.Equal(got, want) {
		t.Errorf("the remote has the branches %v, want %v", got, want)
	}
	if got := branchesOf(t, here.root); !slices.Equal(got, want) {
		t.Errorf("the host has the branches %v, want %v", got, want)
	}
	if got := here.git(t, "symbolic-ref", "--short", "HEAD"); !slices.Equal([]string{got}, want) {
		t.Errorf("the host is on the branch %s, want %v", got, want)
	}
}

func checkSentAll(t *testing.T, here host, remote string) {
	t.Helper()
	branch := here.git(t, "symbolic-ref", "HEAD")
	if at := strings.TrimSpace(gittest.Git(t, remote, "rev-parse", branch)); at != here.git(t, "rev-parse", "HEAD") {
		t.Errorf("the remote is at %s, want it where the host is", at)
	}
}

func TestRecordsCreatedOnABranchOfAnotherNameJoinTheDefaultBranchOfTheRemoteAndCreateNoBranchThere(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := preparedBeforeTheRemote(t, remote)

	out := here.mustExchange(t)

	if out.Arrived != 5 || out.Sent != 4 {
		t.Errorf("Exchange() = %+v, want the five commits of the remote arrived, and the three of the preparation sent with their join", out)
	}
	checkContent(t, here.root, story, before)
	checkContent(t, here.root, "sample/stories/S002.md", titled("b"))
	for _, file := range []string{".gitignore", hooksFile, markdownFile} {
		if !here.has("../../" + file) {
			t.Errorf("%s is gone, want what this host had kept", file)
		}
	}
	checkBranches(t, here, remote, "master")
	checkSentAll(t, here, remote)
	there.mustExchange(t)
	checkSame(t, here, there)

	t.Run("and the next time nothing is sent", func(t *testing.T) {
		if again := here.mustSync(t); again.Arrived != 0 || again.Sent != 0 {
			t.Errorf("Sync() after the join = %+v, want nothing to send and nothing new", again)
		}
		checkBranches(t, here, remote, "master")
	})
}

func TestItemsCreatedOnABranchOfAnotherNameJoinThoseOfTheRemoteAndNoneIsLost(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := preparedBeforeTheRemote(t, "")
	mustWrite(t, here.Store, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, here.Store, "create iteration", "sample/iterations/01.md", "---\nstatus: open\n---\n# a\n")
	mustWrite(t, here.Store, "create story", story, titled("of this host"))
	mustWrite(t, here.Store, "create project", "other/project.md", "---\n---\n")
	here = host{gitstore.New(here.root, "acme/repo", remote), here.root}

	out := here.mustExchange(t)

	if len(out.Renumbered) != 1 || out.Renumbered[0].From != 1 || out.Renumbered[0].To != 3 {
		t.Errorf("Exchange() = %+v, want the story 1 of this host told as 3", out)
	}
	checkContent(t, here.root, story, before)
	checkContent(t, here.root, "sample/stories/S002.md", titled("b"))
	checkContent(t, here.root, "sample/stories/S003.md", titled("of this host"))
	checkContent(t, here.root, "other/project.md", "---\n---\n")
	checkBranches(t, here, remote, "master")
	checkSentAll(t, here, remote)
	there.mustExchange(t)
	checkSame(t, here, there)
	checkContent(t, there.root, "sample/stories/S003.md", titled("of this host"))
}

func TestAHostWithNoRecordsTakesThoseOfARemoteWhoseBranchHasAnotherName(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := newHost(t, remote)

	if out := here.mustExchange(t); out.Arrived != 5 || out.Sent != 0 {
		t.Errorf("Exchange() = %+v, want the five commits of the remote arrived and none sent", out)
	}

	checkBranches(t, here, remote, "master")
	checkSame(t, here, there)
}

func TestTheDefaultBranchIsFollowedAlsoWhenTheRemoteHasABranchOfTheNameOfThisHost(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	another := preparedBeforeTheRemote(t, "")
	another.git(t, "push", "--quiet", remote, "main")
	here := preparedBeforeTheRemote(t, remote)

	here.mustExchange(t)

	checkContent(t, here.root, story, before)
	if got, want := branchesOf(t, remote), []string{"main", "master"}; !slices.Equal(got, want) {
		t.Errorf("the remote has the branches %v, want %v", got, want)
	}
	if at := strings.TrimSpace(gittest.Git(t, remote, "rev-parse", "main")); at != another.git(t, "rev-parse", "HEAD") {
		t.Errorf("the other branch of the remote is at %s, want it left where it was", at)
	}
	checkSentAll(t, here, remote)
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestARemoteWhoseDefaultBranchHasTheNameOfThisHostIsJoinedAsBefore(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "main")
	here := preparedBeforeTheRemote(t, remote)

	if out := here.mustExchange(t); out.Arrived != 5 || out.Sent != 4 {
		t.Errorf("Exchange() = %+v, want the five commits of the remote arrived, and the three of the preparation sent with their join", out)
	}

	checkContent(t, here.root, story, before)
	checkBranches(t, here, remote, "main")
	checkSentAll(t, here, remote)
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestAnEmptyRemoteTakesTheBranchOfThisHostWhateverItsHeadNames(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote := emptyRemoteThatNames(t, "master")
	here := preparedBeforeTheRemote(t, remote)

	if out := here.mustExchange(t); out.Sent != 3 || out.Arrived != 0 {
		t.Errorf("Exchange() with an empty remote = %+v, want the three commits of the preparation sent", out)
	}

	checkBranches(t, here, remote, "main")
	checkSentAll(t, here, remote)
}

func TestABranchOfThisHostWithTheNameOfTheDefaultOneAndOtherCommitsIsLeftToThePerson(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := preparedBeforeTheRemote(t, remote)
	other := here.git(t, "commit-tree", "-m", "of the person", "HEAD^{tree}")
	here.git(t, "update-ref", "refs/heads/master", other)
	head := here.git(t, "rev-parse", "HEAD")

	checkSays(t, here.Exchange(), 3, "the remote keeps the records on its default branch, master", "git branch --move master")

	if got, want := branchesOf(t, here.root), []string{"main", "master"}; !slices.Equal(got, want) {
		t.Errorf("the host has the branches %v, want %v", got, want)
	}
	if main, master := here.git(t, "rev-parse", "main"), here.git(t, "rev-parse", "master"); main != head || master != other || here.git(t, "symbolic-ref", "HEAD") != "refs/heads/main" {
		t.Errorf("the branches of the host are at %s and %s, want them as they were, at %s and %s", main, master, head, other)
	}
	if got, want := branchesOf(t, remote), []string{"master"}; !slices.Equal(got, want) {
		t.Errorf("the remote has the branches %v, want %v", got, want)
	}
	if at := strings.TrimSpace(gittest.Git(t, remote, "rev-parse", "master")); at != there.git(t, "rev-parse", "HEAD") {
		t.Errorf("the remote is at %s, want it left where it was", at)
	}

	t.Run("and goes on when the person renames it", func(t *testing.T) {
		here.git(t, "branch", "--move", "master", "kept")
		here.mustSync(t)
		checkContent(t, here.root, story, before)
		checkSentAll(t, here, remote)
		if at := here.git(t, "rev-parse", "kept"); at != other {
			t.Errorf("the branch of the person is at %s, want it left at %s", at, other)
		}
	})
}

func TestAChangeOfBranchThatWasCutHalfWayIsFinished(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := preparedBeforeTheRemote(t, remote)
	here.git(t, "branch", "master")

	here.mustExchange(t)

	checkContent(t, here.root, story, before)
	checkBranches(t, here, remote, "master")
	checkSentAll(t, here, remote)
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestTheDefaultBranchIsReadAlsoWhileWhatGitLeftBehindHoldsItsOutput(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := preparedBeforeTheRemote(t, remote)
	// As an ssh that keeps its connection for the next command, which the test ends.
	gittest.BeforeGit(t, "ls-remote", func(call *standin.Call) standin.Then {
		call.LeaveBehind(standin.Left{For: time.Minute})
		return standin.GoOn
	})

	here.mustExchange(t)

	checkContent(t, here.root, story, before)
	checkBranches(t, here, remote, "master")
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestAHostStaysOnABranchThatItAlreadySharesWithTheRemoteUntilThePersonRenamesIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote, there := remoteWithRecordsOn(t, "master")
	here := preparedBeforeTheRemote(t, remote)
	// As an xp that sent the branch of the host by its own name left it.
	here.git(t, "push", "--quiet", remote, "main")
	for _, sent := range []string{"refs/remotes/origin/main", "refs/xp/known/main"} {
		here.git(t, "update-ref", sent, "HEAD")
	}

	if out := here.mustSync(t); out.Arrived != 0 || out.Sent != 0 || here.has(story) {
		t.Errorf("Sync() on a branch that is shared = %+v, want the host left on it", out)
	}
	if got, want := branchesOf(t, here.root), []string{"main"}; !slices.Equal(got, want) {
		t.Errorf("the host has the branches %v, want %v", got, want)
	}

	here.git(t, "branch", "--move", "main", "master")
	if out := here.mustSync(t); out.Arrived != 5 || out.Sent != 4 {
		t.Errorf("Sync() after the person renamed the branch = %+v, want the records of the remote joined with those of this host", out)
	}
	checkContent(t, here.root, story, before)
	checkSentAll(t, here, remote)
	here.git(t, "push", "--quiet", "origin", "--delete", "main")
	if again := here.mustSync(t); again.Arrived != 0 || again.Sent != 0 {
		t.Errorf("Sync() after the join = %+v, want nothing to send and nothing new", again)
	}
	checkBranches(t, here, remote, "master")
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestTheOnlyBranchOfARemoteIsTakenWhenItsHeadNamesNoneWithCommits(t *testing.T) {
	for name, remoteOf := range map[string]func(t *testing.T) (string, host){
		"a head that names a branch that is not there": func(t *testing.T) (string, host) {
			remote := emptyRemoteThatNames(t, "main")
			return remote, sendsRecordsOn(t, remote, "master")
		},
		"a head that names no branch": func(t *testing.T) (string, host) {
			remote, there := remoteWithRecordsOn(t, "master")
			gittest.Git(t, remote, "update-ref", "--no-deref", "HEAD", there.git(t, "rev-parse", "HEAD"))
			return remote, there
		},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			gitstore.FetchAlways(t)
			remote, there := remoteOf(t)
			here := preparedBeforeTheRemote(t, remote)

			if out := here.mustExchange(t); out.Arrived != 5 || out.Sent != 4 {
				t.Errorf("Exchange() = %+v, want the five commits of the remote arrived, and the three of the preparation sent with their join", out)
			}

			checkContent(t, here.root, story, before)
			if !here.has("../../" + hooksFile) {
				t.Errorf("%s is gone, want what this host had kept", hooksFile)
			}
			checkBranches(t, here, remote, "master")
			checkSentAll(t, here, remote)
			if again := here.mustSync(t); again.Arrived != 0 || again.Sent != 0 {
				t.Errorf("Sync() after the join = %+v, want nothing to send and nothing new", again)
			}
			checkBranches(t, here, remote, "master")
			there.mustExchange(t)
			checkSame(t, here, there)

			fresh := newHost(t, remote)
			fresh.mustExchange(t)
			checkSame(t, here, fresh)
		})
	}
}

func TestSeveralBranchesOfARemoteWhoseHeadNamesNoneAreLeftToThePersonToChooseFrom(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote := emptyRemoteThatNames(t, "trunk")
	there := sendsRecordsOn(t, remote, "master")
	gittest.Git(t, remote, "branch", "apart", "master~1")
	here := preparedBeforeTheRemote(t, remote)
	head, refs := here.git(t, "rev-parse", "HEAD"), gittest.Git(t, remote, "for-each-ref")

	checkSays(t, here.Exchange(), 3, "the remote has the branches apart and master, and its HEAD names none of them", "git branch --move main")

	if got, want := branchesOf(t, here.root), []string{"main"}; !slices.Equal(got, want) || here.git(t, "rev-parse", "main") != head || here.has(story) {
		t.Errorf("the host has the branches %v, want only main, where it was", got)
	}
	if after := gittest.Git(t, remote, "for-each-ref"); after != refs {
		t.Errorf("the remote has\n%s\nwant it as it was,\n%s", after, refs)
	}

	t.Run("and the one that the person names is joined", func(t *testing.T) {
		here.git(t, "branch", "--move", "main", "master")
		here.mustSync(t)
		checkContent(t, here.root, story, before)
		checkSentAll(t, here, remote)
		if got, want := branchesOf(t, remote), []string{"apart", "master"}; !slices.Equal(got, want) {
			t.Errorf("the remote has the branches %v, want %v", got, want)
		}
		there.mustExchange(t)
		checkSame(t, here, there)
	})
}
