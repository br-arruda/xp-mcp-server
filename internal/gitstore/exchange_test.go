package gitstore_test

import (
	"errors"
	"fmt"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

type host struct {
	gitstore.Store
	root string
}

func newRemote(t *testing.T) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "records.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", "--initial-branch=main", remote)
	return remote
}

func newHost(t *testing.T, remote string) host {
	t.Helper()
	root := filepath.Join(t.TempDir(), "records")
	return host{gitstore.New(root, "acme/repo", remote), root}
}

// They have the same records: a project with an iteration and the stories 1 and 2.
func twoHosts(t *testing.T) (here, there host, remote string) {
	t.Helper()
	return twoHostsOf(t, records.LastModel)
}

func twoHostsOf(t *testing.T, model int) (here, there host, remote string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	remote = newRemote(t)
	here, there = newHost(t, remote), newHost(t, remote)
	mustWriteUsing(t, here.Store, records.ModelMark{Version: model}, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, here.Store, "create iteration", "sample/iterations/01.md", "---\nstatus: open\n---\n# a\n")
	mustWrite(t, here.Store, "create story", story, before)
	mustWrite(t, here.Store, "create story", "sample/stories/S002.md", titled("b"))
	here.mustExchange(t)
	there.mustExchange(t)
	gitstore.FetchAlways(t)
	return here, there, remote
}

func titled(title string) string { return strings.Replace(before, "# a", "# "+title, 1) }

func (h host) mustExchange(t *testing.T) gitstore.Outcome {
	t.Helper()
	out := h.Exchange()
	if out.Waiting != 0 || out.Reason != "" {
		t.Fatalf("Exchange() = %+v, want all sent and nothing to say", out)
	}
	return out
}

func (h host) mustSync(t *testing.T) gitstore.Outcome {
	t.Helper()
	out := h.Sync()
	if out.Waiting != 0 || out.Reason != "" {
		t.Fatalf("Sync() = %+v, want all sent and nothing to say", out)
	}
	return out
}

func (h host) git(t *testing.T, args ...string) string {
	t.Helper()
	return strings.TrimSpace(gittest.Git(t, h.root, append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...))
}

func (h host) has(path string) bool {
	_, err := os.Stat(filepath.Join(h.root, "acme/repo", path))
	return err == nil
}

func checkSame(t *testing.T, here, there host) {
	t.Helper()
	for _, h := range []host{here, there} {
		checkStatus(t, h.root, "")
	}
	if a, b := here.git(t, "rev-parse", "HEAD"), there.git(t, "rev-parse", "HEAD"); a != b {
		t.Errorf("the two hosts are at %s and %s, want the same commit", a, b)
	}
}

func checkSays(t *testing.T, out gitstore.Outcome, waiting int, says ...string) {
	t.Helper()
	for _, part := range says {
		if out.Waiting != waiting || !strings.Contains(out.Reason, part) || strings.Contains(out.Reason, "\n") {
			t.Errorf("outcome = %+v, want %d commits waiting and %q, in one line", out, waiting, part)
		}
	}
}

func TestAWriteGoesToTheRemoteAndWhenItIsAheadJoinsItFirst(t *testing.T) {
	here, there, remote := twoHosts(t)
	checkSame(t, here, there)

	mustWrite(t, here.Store, "change 1", story, titled("from here"))
	if out := here.mustExchange(t); out.Sent != 1 {
		t.Errorf("Exchange() = %+v, want one commit sent", out)
	}
	mustWrite(t, there.Store, "change 2", "sample/stories/S002.md", titled("from there"))
	if out := there.mustExchange(t); out.Sent != 2 || out.Arrived != 1 {
		t.Errorf("Exchange() = %+v, want the change and the join sent, and one commit arrived", out)
	}
	here.mustExchange(t)

	checkSame(t, here, there)
	checkContent(t, here.root, story, titled("from here"))
	checkContent(t, here.root, "sample/stories/S002.md", titled("from there"))
	if at := strings.TrimSpace(gittest.Git(t, remote, "rev-parse", "main")); at != here.git(t, "rev-parse", "HEAD") {
		t.Errorf("the remote is at %s, want it where the hosts are", at)
	}
}

func TestARemoteThatIsOnlyAheadArrivesWithoutACommitOfAJoin(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, here.Store, "change 1", story, titled("from here"))
	here.mustExchange(t)

	if out := there.mustExchange(t); out.Arrived != 1 || out.Sent != 0 {
		t.Errorf("Exchange() = %+v, want one commit arrived", out)
	}

	checkSame(t, here, there)
	if merges := there.git(t, "rev-list", "--merges", "--count", "HEAD"); merges != "0" {
		t.Errorf("%s merges, want none", merges)
	}
}

func TestOfflineNothingFailsAndTheNextCommandWithNetworkSendsEverythingAlsoWhatWasChangedByHand(t *testing.T) {
	here, there, remote := twoHosts(t)
	away := remote + ".away"
	if err := os.Rename(remote, away); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, here.Store, "change 1", story, titled("first"))
	checkSays(t, here.Exchange(), 1, "does not appear to be a git repository")
	mustWrite(t, here.Store, "change 1", story, titled("second"))
	checkSays(t, here.Exchange(), 2, "does not appear to be a git repository")
	byHand(t, here.root, "sample/stories/S002.md", titled("by hand"))
	mustWrite(t, there.Store, "create", "sample/stories/S003.md", titled("from there"))
	checkSays(t, there.Exchange(), 1, "does not appear")
	if err := os.Rename(away, remote); err != nil {
		t.Fatal(err)
	}

	here.mustExchange(t)
	there.mustExchange(t)
	here.mustExchange(t)

	checkSame(t, here, there)
	checkContent(t, there.root, story, titled("second"))
	checkContent(t, there.root, "sample/stories/S002.md", titled("by hand"))
	checkContent(t, here.root, "sample/stories/S003.md", titled("from there"))
}

func TestARecentFetchIsNotDoneAgainUnlessSomethingWaits(t *testing.T) {
	here, there, _ := twoHosts(t)
	gitstore.FetchRecently(t)
	here.mustExchange(t)
	mustWrite(t, there.Store, "change 1", story, titled("from there"))
	there.mustExchange(t)
	called := filepath.Join(t.TempDir(), "called")
	gittest.BeforeGit(t, "fetch", standin.Touch(called))

	here.mustExchange(t)
	if _, err := os.Stat(called); err == nil {
		t.Error("a read fetched again at once")
	}
	if out := here.mustSync(t); out.Arrived != 1 {
		t.Errorf("Sync() = %+v, want the commit of the other host", out)
	}
	mustWrite(t, there.Store, "change 1", story, titled("again from there"))
	there.mustExchange(t)
	if out := here.ExchangeNow(); out.Arrived != 1 || out.Reason != "" {
		t.Errorf("ExchangeNow() = %+v, want the commit of the other host", out)
	}
}

func TestAConnectionThatHangsIsLeftAfterTheLimitAndTheNextCommandsDoNotWaitForIt(t *testing.T) {
	here, _, _ := twoHosts(t)
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	pid := filepath.Join(t.TempDir(), "pid")
	// As one of ssh may, it does not end when it is asked to.
	gittest.BeforeGit(t, "fetch", func(call *standin.Call) standin.Then {
		left := call.LeaveBehind(standin.Left{For: 5 * time.Minute, IgnoringTheAskToEnd: true})
		if err := os.WriteFile(pid, []byte(strconv.Itoa(left)), 0o600); err != nil {
			t.Error(err)
		}
		call.UntilItIsGone()
		return standin.Exit(1)
	})
	mustWrite(t, here.Store, "change 1", story, titled("one"))
	started := time.Now()

	checkSays(t, here.Exchange(), 1, "the remote did not answer in 2s")

	if took := time.Since(started); took > time.Minute {
		t.Errorf("Exchange() took %v, want about its limit", took)
	}
	waitUntil(t, "the connection that the command left ends", func() bool {
		output, err := exec.Command("ps", "-o", "stat=", "-p", strings.TrimSpace(contentOf(t, pid))).Output()
		return err != nil || strings.HasPrefix(string(output), "Z")
	})
	if err := os.Remove(pid); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, here.Store, "change 1", story, titled("two"))
	checkSays(t, here.Exchange(), 2, "the remote did not answer in 2s")
	checkSays(t, here.ExchangeNow(), 2, "the remote did not answer in 2s")
	if _, err := os.Stat(pid); err == nil {
		t.Error("the next command went to the network again at once")
	}
	here.Sync()
	if _, err := os.Stat(pid); err != nil {
		t.Errorf("Sync() did not go to the network: %v", err)
	}
}

func hang(call *standin.Call) standin.Then {
	call.UntilItIsGone()
	return standin.Exit(1)
}

func countFetches(t *testing.T, play standin.Play) *atomic.Int32 {
	t.Helper()
	var fetches atomic.Int32
	gittest.BeforeGit(t, "fetch", func(call *standin.Call) standin.Then {
		fetches.Add(1)
		return play(call)
	})
	return &fetches
}

func TestInAPauseThatBeganWithNothingToCorrectAReadingLeavesWhatThePersonIsChanging(t *testing.T) {
	here, _, _ := twoHosts(t)
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	countFetches(t, hang)
	checkSays(t, here.Exchange(), 0, "the remote did not answer in 2s")
	byHand(t, here.root, story, titled("half wri"))

	checkSays(t, here.Exchange(), 0, "the remote did not answer in 2s")

	checkStatus(t, here.root, " M acme/repo/"+story+"\n")
}

func TestOfCallsAtOnceOnARemoteThatHangsOnlyOneGoesToItAndTheOthersAnswerWithIt(t *testing.T) {
	here, _, _ := twoHosts(t)
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	connections := countFetches(t, hang)

	outcomes := make(chan gitstore.Outcome)
	for range 3 {
		go func() { outcomes <- here.ExchangeNow() }()
	}

	for range 3 {
		checkSays(t, <-outcomes, 0, "the remote did not answer in 2s")
	}
	if connections.Load() != 1 {
		t.Errorf("they went to the remote %d times, want 1", connections.Load())
	}
}

// hold takes a lock of xp in the folder of git, as another command at work.
func hold(t *testing.T, h host, file string) (free func()) {
	t.Helper()
	held, err := os.OpenFile(filepath.Join(h.root, ".git", file), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Take(held, lock.Alone); err != nil {
		t.Fatal(err)
	}
	return func() { _ = held.Close() }
}

func holdFor(t *testing.T, h host, file string, long time.Duration) {
	t.Helper()
	time.AfterFunc(long, hold(t, h, file))
}

func TestTheLimitOfTheRemoteCountsNeitherTheWorkHereNorTheWaitForALock(t *testing.T) {
	here, _, _ := twoHosts(t)
	gitstore.NetworkTakesOnly(t, 2*time.Second)

	mustWrite(t, here.Store, "change 1", story, titled("after the lock of the records"))
	holdFor(t, here, "xp-lock", 3*time.Second)
	here.mustExchange(t)

	mustWrite(t, here.Store, "change 1", story, titled("after the lock of the network"))
	holdFor(t, here, "xp-network", 3*time.Second)
	if out := here.ExchangeNow(); out.Waiting != 0 || out.Reason != "" {
		t.Errorf("ExchangeNow() = %+v, want all sent and nothing to say", out)
	}

	mustWrite(t, here.Store, "change 1", story, titled("on a loaded machine"))
	// Each count of commits here takes as long as a loaded machine may.
	gittest.BeforeGit(t, "rev-list", standin.Take(time.Second))
	here.mustExchange(t)
}

func TestWhoWaitedInVainForAnotherCommandAtTheRemoteIsToldSoAlsoWithNothingToSend(t *testing.T) {
	here, _, _ := twoHosts(t)
	gitstore.WaitForALockOnly(t, 2*time.Second)
	defer hold(t, here, "xp-network")()

	out := here.ExchangeNow()

	checkSays(t, out, 0, "another command of xp is at work with the remote now")
	if out.UpToDate {
		t.Errorf("ExchangeNow() = %+v, want it not to be taken for a look at the remote", out)
	}
}

func TestAFailureOfTheRemoteThatMadeNobodyWaitPausesNothingOnALoadedMachine(t *testing.T) {
	here, _, remote := twoHosts(t)
	gitstore.SlowAfter(t, time.Second)
	away := remote + ".away"
	if err := os.Rename(remote, away); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, here.Store, "change 1", story, titled("offline"))
	gittest.BeforeGit(t, "rev-list", standin.Take(time.Second))

	checkSays(t, here.Exchange(), 1, "does not appear to be a git repository")

	if err := os.Rename(away, remote); err != nil {
		t.Fatal(err)
	}
	here.mustExchange(t)
}

func TestAnotherCommandWritesWhileTheNetworkHangsAndWhatItWroteGoesWithTheOther(t *testing.T) {
	here, there, _ := twoHosts(t)
	folder := t.TempDir()
	waiting, goOn := filepath.Join(folder, "waiting"), filepath.Join(folder, "go-on")
	gittest.BeforeGit(t, "fetch", func(call *standin.Call) standin.Then {
		if err := os.WriteFile(waiting, nil, 0o600); err != nil {
			t.Error(err)
		}
		for _, err := os.Stat(goOn); err != nil && call.Sleep(10*time.Millisecond); _, err = os.Stat(goOn) {
		}
		return standin.GoOn
	})
	done := make(chan gitstore.Outcome)
	go func() { done <- here.Exchange() }()
	waitForFile(t, waiting)

	mustWrite(t, here.Store, "change 1", story, titled("meanwhile"))
	checkSays(t, here.Exchange(), 1, "another command of xp is at work with the remote now")
	if err := os.WriteFile(goOn, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if out := <-done; out.Waiting != 0 || out.Sent != 1 {
		t.Errorf("the command that had the network = %+v, want it to send what the other wrote", out)
	}
	there.mustExchange(t)
	checkContent(t, there.root, story, titled("meanwhile"))
}

func TestAfterItsOwnWriteACommandThatFindsAnotherAtTheRemoteWaitsForNoTurnInTheRecords(t *testing.T) {
	here, _, _ := twoHosts(t)
	mustWrite(t, here.Store, "change 1", story, titled("one"))
	gitstore.WaitForALockOnly(t, 50*time.Millisecond)
	letGoOfTheRemote := hold(t, here, "xp-network")
	letGoOfTheRecords := hold(t, here, "xp-lock")

	checkSays(t, here.Exchange(), 1, "another command of xp is at work with the remote now")

	letGoOfTheRemote()
	letGoOfTheRecords()
	if out := here.mustExchange(t); out.Sent != 1 {
		t.Errorf("the next command = %+v, want it to send what waited", out)
	}
}

// inSecond takes a record of the iteration 1 to the 2.
func inSecond(content string) string {
	return strings.Replace(content, "iteration: 1\n", "iteration: 2\n", 1)
}

func dated(title, status, updated, criteria string) string {
	return "---\nstatus: " + status + "\niteration: 1\npriority: high\ncreated_at: 2026-01-01\nupdated_at: " + updated +
		"\n---\n# " + title + "\n\n## Acceptance criteria\n\n" + criteria + "\n"
}

func TestTheSameItemChangedOnBothSidesJoinsAndTheLaterDateStays(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, here.Store, "change", story, dated("a", "pending", "2026-01-01T00:00:00.000Z", "a"))
	here.mustExchange(t)
	there.mustExchange(t)
	mustWrite(t, here.Store, "change", story, dated("a", "pending", "2026-01-03T00:00:00.000Z", "a, better"))
	here.mustExchange(t)
	mustWrite(t, there.Store, "change", story, dated("b", "pending", "2026-01-02T00:00:00.000Z", "a"))

	there.mustExchange(t)
	here.mustExchange(t)

	checkSame(t, here, there)
	checkContent(t, here.root, story, dated("b", "pending", "2026-01-03T00:00:00.000Z", "a, better"))
}

func TestAnItemMovedOnOneSideAndEditedOnTheOtherIsInItsNewIterationWithTheEdit(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, here.Store, "create", "sample/iterations/02.md", "---\nstatus: open\n---\n# b\n")
	mustWrite(t, here.Store, "change", story, dated("a", "pending", "2026-01-01T00:00:00.000Z", "a"))
	here.mustExchange(t)
	there.mustExchange(t)
	mustWrite(t, here.Store, "move", story, inSecond(dated("a", "pending", "2026-01-01T00:00:00.000Z", "a")))
	here.mustSync(t)
	mustWrite(t, there.Store, "change", story, dated("a", "pending", "2026-01-02T00:00:00.000Z", "better"))

	there.mustExchange(t)
	here.mustExchange(t)

	checkSame(t, here, there)
	checkContent(t, here.root, story, inSecond(dated("a", "pending", "2026-01-02T00:00:00.000Z", "better")))
}

// What another host wrote of the file has not arrived where the person is changing it.
func TestNothingArrivesOverAChangeByHandThatCannotBeCommitted(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "change", story, titled("from there"))
	mustWrite(t, there.Store, "create", "sample/stories/S003.md", titled("also from there"))
	mustWrite(t, there.Store, "change", "sample/stories/S002.md", titled("two"))
	there.mustExchange(t)
	for path, content := range map[string]string{story: "broken", "sample/stories/S003.md": "broken too"} {
		byHand(t, here.root, path, content)
		was := here.git(t, "rev-parse", "HEAD")

		checkSays(t, here.Exchange(), 0, filepath.Join(here.root, "acme/repo", path), "a change by hand")

		checkContent(t, here.root, path, content)
		checkContent(t, here.root, "sample/stories/S002.md", titled("b"))
		if now := here.git(t, "rev-parse", "HEAD"); now != was {
			t.Error("the branch changed with nothing joined")
		}
		if path == story {
			byHand(t, here.root, story, before)
		} else if err := os.Remove(filepath.Join(here.root, "acme/repo", path)); err != nil {
			t.Fatal(err)
		}
	}
	here.mustExchange(t)
	checkSame(t, here, there)
}

func TestWhatThePersonIgnoresIsNotLostToWhatArrives(t *testing.T) {
	here, there, _ := twoHosts(t)
	if err := errors.Join(os.MkdirAll(filepath.Join(here.root, ".git/info"), 0o700),
		os.WriteFile(filepath.Join(here.root, ".git/info/exclude"), []byte("S003.md\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	byHand(t, here.root, "sample/stories/S003.md", "mine")
	mustWrite(t, there.Store, "create", "sample/stories/S003.md", titled("from there"))
	there.mustExchange(t)

	checkSays(t, here.Exchange(), 0, "S003.md")

	checkContent(t, here.root, "sample/stories/S003.md", "mine")
}

func TestNothingArrivesThroughAFolderThatIsALink(t *testing.T) {
	here, there, _ := twoHosts(t)
	mine, linked := t.TempDir(), filepath.Join(here.root, "acme/repo/sample/spikes/K003")
	if err := errors.Join(os.MkdirAll(filepath.Join(here.root, ".git/info"), 0o700), os.MkdirAll(filepath.Dir(linked), 0o700),
		os.WriteFile(filepath.Join(here.root, ".git/info/exclude"), []byte("K003\n"), 0o600), os.Symlink(mine, linked)); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, there.Store, "create", "sample/spikes/K003/README.md", spikeText)
	there.mustExchange(t)

	checkSays(t, here.Exchange(), 0, linked+" is a link")

	if left, err := os.ReadDir(mine); err != nil || len(left) != 0 {
		t.Errorf("the folder of the person has %v (%v), want nothing", left, err)
	}
	if err := os.Remove(linked); err != nil {
		t.Fatal(err)
	}
	here.mustExchange(t)
	checkSame(t, here, there)
}

func TestWhatElseAPersonHasInTheRepositoryGoesAsItIs(t *testing.T) {
	here, there, _ := twoHosts(t)
	// Windows has no name with a tab, and a person there makes a file executable, and a link, in git alone.
	odd, link := "with a\ttab é", func() error { return os.Symlink("run.sh", filepath.Join(here.root, "link")) }
	if system.Windows() {
		odd, link = "with é", func() error { return os.WriteFile(filepath.Join(here.root, "link"), []byte("run.sh"), 0o600) }
	}
	if err := errors.Join(os.WriteFile(filepath.Join(here.root, "run.sh"), []byte("echo run\n"), 0o700), link(),
		os.WriteFile(filepath.Join(here.root, odd), []byte{0, 1, 2}, 0o600), os.WriteFile(filepath.Join(here.root, "place"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	here.git(t, "add", "--all")
	if system.Windows() {
		here.git(t, "update-index", "--chmod=+x", "run.sh")
		object := strings.TrimSpace(here.git(t, "hash-object", "-w", "link"))
		here.git(t, "update-index", "--cacheinfo", "120000,"+object+",link")
	}
	here.git(t, "commit", "--quiet", "--message", "mine")
	here.mustExchange(t)
	there.mustExchange(t)
	checkSame(t, here, there)
	if info, err := os.Stat(filepath.Join(there.root, "run.sh")); !system.Windows() && (err != nil || info.Mode().Perm()&0o100 == 0) {
		t.Errorf("run.sh = %v (%v), want it executable", info, err)
	}
	if modes := there.git(t, "ls-tree", "--format=%(objectmode) %(path)", "HEAD", "run.sh", "link"); modes != "120000 link\n100755 run.sh" {
		t.Errorf("git has %q, want run.sh executable and the link", modes)
	}

	here.git(t, "rm", "--quiet", "place", "link")
	if err := errors.Join(os.Mkdir(filepath.Join(here.root, "place"), 0o700), os.WriteFile(filepath.Join(here.root, "place/inside"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	here.git(t, "add", "--all")
	here.git(t, "commit", "--quiet", "--message", "a folder in the place of a file")
	here.mustExchange(t)
	there.mustExchange(t)
	checkSame(t, here, there)

	here.git(t, "rm", "-r", "--quiet", "place")
	if err := os.WriteFile(filepath.Join(here.root, "place"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	here.git(t, "add", "--all")
	here.git(t, "commit", "--quiet", "--message", "and back")
	here.mustExchange(t)
	there.mustExchange(t)
	checkSame(t, here, there)
}

func TestTheFirstUse(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	gitstore.FetchAlways(t)
	remote := newRemote(t)
	here, there := newHost(t, remote), newHost(t, remote)
	here.mustExchange(t)

	mustWriteUsing(t, here.Store, records.ModelMark{Version: records.LastModel}, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, here.Store, "create iteration", "sample/iterations/01.md", "---\nstatus: open\n---\n# a\n")
	mustWrite(t, here.Store, "create story", story, before)
	if out := here.mustExchange(t); out.Sent != 4 {
		t.Errorf("Exchange() with an empty remote = %+v, want the three commits and the one of the rules sent", out)
	}

	mustWrite(t, there.Store, "create project", "other/project.md", "---\n---\n")
	mustWrite(t, there.Store, "create iteration", "other/iterations/01.md", "---\nstatus: open\n---\n# b\n")
	if out := there.mustExchange(t); out.Arrived != 4 || len(out.Renumbered) != 0 {
		t.Errorf("Exchange() with no common history = %+v, want the four commits joined", out)
	}
	here.mustExchange(t)
	checkSame(t, here, there)

	third := newHost(t, remote)
	third.mustExchange(t)
	checkSame(t, here, third)
	checkContent(t, third.root, story, before)
}

func TestAPushWhoseAnswerWasLostIsNotDoneAgain(t *testing.T) {
	here, there, _ := twoHosts(t)
	git := gittest.RealGit(t)
	t.Run("cut", func(t *testing.T) {
		gittest.BeforeGit(t, "push", func(call *standin.Call) standin.Then {
			_, _ = call.Run(git, call.Args...)
			call.Complain("fatal: the remote end hung up unexpectedly\n")
			return standin.Exit(128)
		})
		mustWrite(t, here.Store, "change 1", story, titled("once"))
		checkSays(t, here.Exchange(), 0)
		checkSays(t, here.Exchange(), 0)
	})

	here.mustExchange(t)
	there.mustExchange(t)

	checkSame(t, here, there)
	checkCommits(t, there.root, "change 1 M "+story, "create story A sample/stories/S002.md")
}

func TestARemoteThatWasRewrittenIsNeitherJoinedNorWrittenOverAndTheWaysOutWork(t *testing.T) {
	rewrites := map[string]func(t *testing.T, there host){
		"another history": func(t *testing.T, there host) {
			there.git(t, "reset", "--quiet", "--hard", "HEAD~2")
			mustWrite(t, there.Store, "another", story, titled("another"))
		},
		"rewound": func(t *testing.T, there host) { there.git(t, "reset", "--quiet", "--hard", "HEAD~2") },
	}
	solutions := map[string]func(t *testing.T, here host){
		"take the remote": func(t *testing.T, here host) { here.git(t, "reset", "--quiet", "--keep", "origin/main") },
		"put back":        func(t *testing.T, here host) { here.git(t, "push", "--quiet", "--force", "origin", "main") },
		"keep both": func(t *testing.T, here host) {
			here.git(t, "merge", "--quiet", "--strategy-option=ours", "--allow-unrelated-histories", "origin/main")
			here.git(t, "push", "--quiet", "origin", "main")
		},
	}
	for rewrite, rewrites := range rewrites {
		for _, fetched := range []bool{false, true} {
			for solution, solve := range solutions {
				t.Run(fmt.Sprint(rewrite, ", ", solution, ", fetched by hand ", fetched), func(t *testing.T) {
					here, there, remote := twoHosts(t)
					gitstore.FetchRecently(t)
					rewrites(t, there)
					there.git(t, "push", "--quiet", "--force", "origin", "main")
					was := gittest.Git(t, remote, "rev-parse", "main")
					if fetched {
						checkSays(t, here.Sync(), 0, "was rewritten")
						here.git(t, "fetch", "--quiet", "origin")
					}

					for n := range 2 {
						mustWrite(t, here.Store, "change", story, titled(fmt.Sprint("goes on ", n)))
						checkSays(t, here.Exchange(), here.ahead(t), "the history of the remote was rewritten", "git fetch origin", "git push --force", "git reset --keep")
					}
					checkSays(t, here.Sync(), here.ahead(t), "was rewritten")
					if now := gittest.Git(t, remote, "rev-parse", "main"); now != was {
						t.Error("the remote changed")
					}

					here.git(t, "fetch", "--quiet", "origin")
					solve(t, here)
					here.mustSync(t)
					checkGoesOn(t, here, there)
				})
			}
		}
	}
}

// The other host may find now that what it had sent was written over in its turn.
func checkGoesOn(t *testing.T, here, there host) {
	t.Helper()
	if out := there.Sync(); strings.Contains(out.Reason, "was rewritten") {
		there.git(t, "fetch", "--quiet", "origin")
		there.git(t, "reset", "--quiet", "--keep", "origin/main")
	}
	for n := range 2 {
		for _, h := range []host{here, there} {
			h.mustSync(t)
			mustWrite(t, h.Store, "change", story, titled(fmt.Sprint("after it ", n, h.root)))
			h.mustExchange(t)
		}
	}
	here.mustSync(t)
	checkSame(t, here, there)
}

// Each time that xp looks where the two sides are may be the one right after the person fetched.
func TestWhatAPersonFetchesMeanwhileIsNotWrittenOver(t *testing.T) {
	here, there, remote := twoHosts(t)
	gitstore.FetchRecently(t)
	for moment := 1; moment <= 6; moment++ {
		mustWrite(t, there.Store, "change", "sample/stories/S002.md", titled(fmt.Sprint("from there ", moment)))
		there.mustExchange(t)
		mustWrite(t, here.Store, "change", story, titled(fmt.Sprint("from here ", moment)))
		t.Run(fmt.Sprint(moment), func(t *testing.T) {
			fetchedAt(t, moment, here, remote)
			here.mustExchange(t)
		})

		there.mustSync(t)
		checkSame(t, here, there)
		checkContent(t, here.root, "sample/stories/S002.md", titled(fmt.Sprint("from there ", moment)))
	}
}

func fetchedAt(t *testing.T, moment int, h host, remote string) {
	t.Helper()
	var looks atomic.Int64
	gittest.BeforeGit(t, "for-each-ref", func(call *standin.Call) standin.Then {
		if looks.Add(1) == int64(moment) {
			_, _ = call.Run("git", "--git-dir="+filepath.Join(h.root, ".git"), "fetch", "--quiet", remote, "+main:refs/remotes/origin/main")
		}
		return standin.GoOn
	})
}

func TestWhatWasTakenOutOfTheRemoteIsNotPutBackWheneverAPersonFetches(t *testing.T) {
	for moment := 1; moment <= 6; moment++ {
		here, there, remote := twoHosts(t)
		gitstore.FetchRecently(t)
		there.git(t, "push", "--quiet", "--force", "origin", "HEAD~1:main")
		was := gittest.Git(t, remote, "rev-parse", "main")
		mustWrite(t, here.Store, "change", story, titled("from here"))

		t.Run(fmt.Sprint(moment), func(t *testing.T) {
			fetchedAt(t, moment, here, remote)
			here.Exchange()
		})

		checkSays(t, here.Sync(), here.ahead(t), "was rewritten")
		if now := gittest.Git(t, remote, "rev-parse", "main"); now != was {
			t.Errorf("fetched at %d, the remote changed", moment)
		}
	}
}

func (h host) ahead(t *testing.T) int {
	t.Helper()
	var count int
	if _, err := fmt.Sscan(h.git(t, "rev-list", "--count", "HEAD", "^origin/main"), &count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestARemoteThatWasEmptiedIsNotFilledAgainByItself(t *testing.T) {
	here, _, remote := twoHosts(t)
	gittest.Git(t, remote, "update-ref", "-d", "refs/heads/main")
	mustWrite(t, here.Store, "change", story, titled("more"))

	checkSays(t, here.Exchange(), 1, "the remote has no longer the branch main", "git push origin main")
	if refs := gittest.Git(t, remote, "for-each-ref"); refs != "" {
		t.Errorf("the remote has %s, want nothing", refs)
	}

	here.git(t, "push", "--quiet", "origin", "main")
	here.mustSync(t)
}

func TestAnotherAddressOfTheRemoteStartsAgain(t *testing.T) {
	here, _, _ := twoHosts(t)
	elsewhere := host{gitstore.New(here.root, "acme/repo", newRemote(t)), here.root}

	if out := elsewhere.mustSync(t); out.Sent != 5 {
		t.Errorf("Sync() with a new and empty remote = %+v, want all sent", out)
	}
}

func TestWithoutARemoteNothingIsDone(t *testing.T) {
	store, root := sample(t)
	before, err := os.ReadDir(filepath.Join(root, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	called := filepath.Join(t.TempDir(), "called")
	gittest.BeforeGit(t, "*", standin.Touch(called))

	if out := store.Exchange(); fmt.Sprint(out) != fmt.Sprint(gitstore.Outcome{}) {
		t.Errorf("Exchange() = %+v, want nothing", out)
	}

	after, err := os.ReadDir(filepath.Join(root, ".git"))
	if _, gitRan := os.Stat(called); err != nil || len(after) != len(before) || gitRan == nil {
		t.Errorf("something was done: %v, %v", after, err)
	}
}

// anSSHThatGoesNowhere puts, by the name given, an ssh that refuses every key, and answers its path and the file where
// it writes, for each call, its arguments, the variables that would let it ask and whether it reaches a terminal. It is
// not put on the PATH: a test names it by its path, because the sh of Git for Windows finds its own ssh first.
func anSSHThatGoesNowhere(t *testing.T, name string) (ssh, said string) {
	t.Helper()
	folder := t.TempDir()
	said = filepath.Join(folder, "said")
	asked := regexp.MustCompile("^(GIT_TERMINAL_PROMPT|GIT_ASKPASS|SSH_ASKPASS)=")
	ssh = standin.Program(t, filepath.Join(folder, name), func(call *standin.Call) standin.Then {
		lines := append([]string{strings.Join(call.Args, " ")}, slices.DeleteFunc(slices.Clone(call.Env), func(variable string) bool { return !asked.MatchString(variable) })...)
		if call.ReachesATerminal {
			lines = append(lines, "has a terminal")
		}
		before, _ := os.ReadFile(said)
		if err := os.WriteFile(said, []byte(string(before)+strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Error(err)
		}
		call.Complain("me@example.invalid: Permission denied (publickey).\n")
		return standin.Exit(255)
	})
	t.Setenv("SSH_ASKPASS", "/bin/true")
	t.Setenv("GIT_ALLOW_PROTOCOL", "ssh")
	return ssh, said
}

// A host that no name server knows, so that an ssh that is not the stand-in fails before it reaches anything.
const nowhere = "git@example.invalid:acme/records.git"

// What a host that never met the remote asks it first, for the name of its default branch.
const firstReach = "ls-remote"

func checkSSHAskedNothing(t *testing.T, said, wants string) {
	t.Helper()
	here := newHost(t, nowhere)
	mustWrite(t, here.Store, "create project", "sample/project.md", "---\n---\n")

	checkSays(t, here.Exchange(), 2, "Permission denied (publickey)")

	content, _ := os.ReadFile(said)
	if got := string(content); !strings.Contains(got, wants) || !strings.Contains(got, "GIT_TERMINAL_PROMPT=0\n") ||
		!strings.Contains(got, "\nGIT_ASKPASS=\n") || !strings.Contains(got, "\nSSH_ASKPASS=\n") || strings.Contains(got, "has a terminal") {
		t.Errorf("ssh was called with %q, want %q and nobody to ask", got, wants)
	}
}

// sshCommandGivenToGit answers the GIT_SSH_COMMAND of the git that xp starts to reach the remote, which is stopped
// there, before it starts any ssh.
func sshCommandGivenToGit(t *testing.T) string {
	t.Helper()
	given := filepath.Join(t.TempDir(), "given")
	gittest.BeforeGit(t, firstReach, func(call *standin.Call) standin.Then {
		for _, variable := range call.Env {
			if command, found := strings.CutPrefix(variable, "GIT_SSH_COMMAND="); found {
				if err := os.WriteFile(given, []byte(command), 0o600); err != nil {
					t.Error(err)
				}
			}
		}
		call.Complain("fatal: Could not read from remote repository.\n")
		return standin.Exit(128)
	})
	here := newHost(t, nowhere)
	mustWrite(t, here.Store, "create project", "sample/project.md", "---\n---\n")
	here.Exchange()
	command, err := os.ReadFile(given)
	if err != nil {
		t.Fatalf("the git of the network was not started, or with no GIT_SSH_COMMAND: %v", err)
	}
	return string(command)
}

func TestTheGitOfThePersonIsUsedWithNoQuestionAndNoCredentialIsSaid(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	ssh, said := anSSHThatGoesNowhere(t, "ssh")
	folder := t.TempDir()
	config, mine, key := filepath.Join(folder, "gitconfig"), filepath.Join(folder, "mine"), filepath.Join(folder, "key")
	// sh takes a \ of Windows for an escape, and the sh of Git for Windows writes a path that starts with / in its own
	// folder for a program that is not of it.
	ssh, mine, key = filepath.ToSlash(ssh), filepath.ToSlash(mine), filepath.ToSlash(key)
	for name, test := range map[string]struct {
		prepare func(t *testing.T)
		// ofSSH is what the stand-in gets after what git is given, where it is the one that git starts.
		given, ofSSH string
	}{
		// Git for Windows starts its own ssh for this one, before the PATH: so only what git is given is looked at.
		"nothing configured":            {func(*testing.T) {}, "ssh -o BatchMode=yes", ""},
		"a blank variable of the shell": {func(t *testing.T) { t.Setenv("GIT_SSH_COMMAND", "  ") }, "ssh -o BatchMode=yes", ""},
		"the configuration of git": {func(t *testing.T) { t.Setenv("GIT_CONFIG_GLOBAL", config) },
			ssh + " -F " + mine + " -o BatchMode=yes", "-F " + mine + " -o BatchMode=yes"},
		"the variable of the shell": {func(t *testing.T) { t.Setenv("GIT_SSH_COMMAND", ssh+" -i "+key) },
			ssh + " -i " + key + " -o BatchMode=yes", "-i " + key + " -o BatchMode=yes"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := errors.Join(os.WriteFile(config, []byte("[core]\n\tsshCommand = "+ssh+" -F "+mine+"\n"), 0o600),
				os.WriteFile(mine, nil, 0o600), os.WriteFile(key, nil, 0o600), os.RemoveAll(said)); err != nil {
				t.Fatal(err)
			}
			test.prepare(t)

			t.Run("what git is given", func(t *testing.T) {
				if got := sshCommandGivenToGit(t); got != test.given {
					t.Errorf("git is given GIT_SSH_COMMAND=%q, want %q", got, test.given)
				}
			})
			if test.ofSSH != "" {
				checkSSHAskedNothing(t, said, test.ofSSH)
			}
		})
	}
}

func TestOnWindowsTheSSHThatGitSSHNamesAsksNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	ssh, said := anSSHThatGoesNowhere(t, "ssh")
	t.Setenv("GIT_SSH", ssh)
	t.Cleanup(system.Pretend(true))

	checkSSHAskedNothing(t, said, "-o BatchMode=yes")
}

func TestOnWindowsAPlinkByAnyWayThatGitTakesItAsksNothing(t *testing.T) {
	for name, test := range map[string]struct {
		program string
		prepare func(t *testing.T, program string)
		// The first arguments that the program gets, before the host.
		wants string
	}{
		"plink of GIT_SSH":            {"plink.exe", func(t *testing.T, program string) { t.Setenv("GIT_SSH", program) }, "-batch git@example.invalid"},
		"plink of the variable":       {"plink.exe", func(t *testing.T, program string) { t.Setenv("GIT_SSH_COMMAND", filepath.ToSlash(program)+" -v") }, "-v -batch git@example.invalid"},
		"tortoiseplink of the config": {"tortoiseplink.exe", withSSHCommand, "-batch git@example.invalid"},
		"a variant that the variable names": {"tunnel.exe", func(t *testing.T, program string) {
			t.Setenv("GIT_SSH", program)
			t.Setenv("GIT_SSH_VARIANT", "putty")
		}, "-batch git@example.invalid"},
		"a variant that the config names": {"tunnel.exe", func(t *testing.T, program string) {
			withSSHCommand(t, program)
			appendToGlobal(t, "[ssh]\n\tvariant = plink\n")
		}, "-batch git@example.invalid"},
		"an ssh that the variable says is simple": {"ssh.exe", func(t *testing.T, program string) {
			t.Setenv("GIT_SSH", program)
			t.Setenv("GIT_SSH_VARIANT", "simple")
		}, "-o BatchMode=yes git@example.invalid"},
		"an ssh that the config says is plink": {"ssh.exe", func(t *testing.T, program string) {
			t.Setenv("GIT_SSH", program)
			appendToGlobal(t, "[ssh]\n\tvariant = plink\n")
		}, "-o BatchMode=yes git@example.invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			program, said := anSSHThatGoesNowhere(t, test.program)
			t.Setenv("GIT_SSH_VARIANT", "")
			if err := os.Unsetenv("GIT_SSH_VARIANT"); err != nil {
				t.Fatal(err)
			}
			test.prepare(t, program)
			t.Cleanup(system.Pretend(true))

			checkSSHAskedNothing(t, said, test.wants)
			content, _ := os.ReadFile(said)
			if batch := strings.Count(string(content), "-batch"); strings.Contains(test.wants, "-batch") && batch != 1 ||
				!strings.Contains(test.wants, "-batch") && batch != 0 {
				t.Errorf("the program was called with %q, want -batch only for a plink, and once", content)
			}
		})
	}
}

func TestAnSSHOfAVariantThatXPDoesNotKnowIsLeftAsThePersonWroteIt(t *testing.T) {
	for _, onWindows := range []bool{true, false} {
		gittest.IsolateFromTheUser(t)
		program, said := anSSHThatGoesNowhere(t, "tunnel.exe")
		t.Setenv("GIT_SSH", program)
		// git takes a variant that it does not know of for ssh, and the program may be another.
		t.Setenv("GIT_SSH_VARIANT", "openssh")
		t.Cleanup(system.Pretend(onWindows))
		here := newHost(t, nowhere)
		mustWrite(t, here.Store, "create project", "sample/project.md", "---\n---\n")

		here.Exchange()

		if content, _ := os.ReadFile(said); !strings.Contains(string(content), "git@example.invalid") ||
			strings.Contains(string(content), "-batch") || strings.Contains(string(content), "BatchMode") {
			t.Errorf("on Windows %v the program was called with %q, want it as git calls it", onWindows, content)
		}
	}
}

func withSSHCommand(t *testing.T, program string) {
	appendToGlobal(t, "[core]\n\tsshCommand = "+filepath.ToSlash(program)+"\n")
}

// appendToGlobal adds to a configuration of git for all the repositories of the person, made for the test.
func appendToGlobal(t *testing.T, text string) {
	t.Helper()
	config := os.Getenv("GIT_CONFIG_GLOBAL")
	if config == os.DevNull {
		config = filepath.Join(t.TempDir(), "gitconfig")
		t.Setenv("GIT_CONFIG_GLOBAL", config)
	}
	before, _ := os.ReadFile(config)
	if err := os.WriteFile(config, append(before, text...), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNoCredentialWrittenInTheAddressIsSaidOrKeptByXP(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="records"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	place := strings.TrimPrefix(server.URL, "http://") + "/acme/records.git"
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "url.file:///nowhere/records.git?token=s3cr3t-word.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_1", "others:")
	t.Setenv("GIT_CONFIG_KEY_0", "url.http://me:s3cr3t-word/1@"+place+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "records:")
	for _, address := range []string{
		"http://me:s3cr3t-word@" + place, "http://s3cr3t-word@" + place, "http://me:s3cr3t%2Dword@" + place, "http://me:s3cr3t-word/1@" + place,
		"http://me:word@s3cr3t-word@" + place, "records:", "others:", "http://" + place + "?token=s3cr3t-word", "http://" + place + "?a b s3cr3t-word",
		"file:///nowhere/records.git?token=a%20s3cr3t-word", "/nowhere/records.git?s3cr3t-word",
	} {
		here := newHost(t, address)
		mustWrite(t, here.Store, "create project", "sample/project.md", "---\n---\n")

		out := here.Exchange()

		left, _ := os.ReadFile(filepath.Join(here.root, ".git/xp-exchange"))
		if out.Reason == "" || out.Waiting != 2 || strings.Contains(out.Reason+string(left), "s3cr3t") {
			t.Errorf("with %s the outcome is %+v and what is left %s, want a reason without the credential", address, out, left)
		}
	}
}

// What git says when it, or ssh, takes a piece of the credential for another part of the address.
func TestNoPieceOfACredentialIsSaid(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	for address, says := range map[string]string{
		"https://s3cr3t-word/1@git.example.com/acme/records.git":             "fatal: unable to access: Could not resolve host: s3cr3t-word",
		"https://s3cr3t%2Dword/1@git.example.com/acme/records.git":           "fatal: unable to access: Could not resolve host: s3cr3t-word",
		"ssh://me:s3cr3t-word@git.example.com/acme/records.git":              "me:s3cr3t-word@git.example.com: Permission denied (publickey).",
		"ssh://word:s3cr3t-word@git.example.com/acme/records.git":            "s3cr3t-word: no such host",
		"https://git.example.com/acme/records.git?private_token=s3cr3t-word": "remote: the token s3cr3t-word is not accepted",
	} {
		t.Run(address, func(t *testing.T) {
			gittest.BeforeGit(t, firstReach, standin.Fail(says+"\n", 128))
			here := newHost(t, address)

			if out := here.Sync(); out.Reason == "" || strings.Contains(out.Reason, "s3cr3t") {
				t.Errorf("the outcome is %+v, want a reason without the credential", out)
			}
		})
	}
}

func TestTheAddressOfACommitIsToldOnlyWhereItIsKnown(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/acme/records.git":               "https://github.com/acme/records/commit/abc",
		"https://me:word@git.example.com:8443/acme/records": "https://git.example.com:8443/acme/records/commit/abc",
		"https://gitlab.com/acme/group/records.git/":        "https://gitlab.com/acme/group/records/-/commit/abc",
		"https://bitbucket.org/acme/records.git":            "https://bitbucket.org/acme/records/commits/abc",
		"git@github.com:acme/records.git":                   "https://github.com/acme/records/commit/abc",
		"ssh://git@gitlab.com:22/acme/records.git":          "https://gitlab.com/acme/records/-/commit/abc",
		"ssh://git@bitbucket.org/acme/records.git":          "https://bitbucket.org/acme/records/commits/abc",
		"git@git.example.com:acme/records.git":              "",
		"ssh://git@git.example.com/acme/records.git":        "",
		"http://github.com/acme/records.git":                "",
		"git://github.com/acme/records.git":                 "",
		"file:///srv/records.git":                           "",
		"/srv/github.com/records.git":                       "",
		"github.com/acme/records.git":                       "",
		"https://me:12/word@github.com/acme/records.git":    "",
		"https://github.com/acme/records.git?token=word":    "",
		"git@github.com:acme/\x1b[31mrecords.git":           "",
		"https://github.com":                                "",
	} {
		if got := gitstore.WebAddress(remote, "abc"); got != want {
			t.Errorf("the address with %s = %q, want %q", remote, got, want)
		}
	}
}

func TestSyncProcess(t *testing.T) {
	remote, root := os.Getenv("GITSTORE_TEST_REMOTE"), os.Getenv("GITSTORE_TEST_HOST")
	if remote == "" {
		t.Skip("run only by the tests that need another process")
	}
	gitstore.New(root, "acme/repo", remote).Sync()
}

func syncProcess(h host, remote string) *exec.Cmd {
	process := exec.Command(os.Args[0], "-test.run=^TestSyncProcess$")
	process.Env = append(os.Environ(), "GITSTORE_TEST_REMOTE="+remote, "GITSTORE_TEST_HOST="+h.root)
	return process
}

// At each of them the folder already has what arrived, and git does not know it yet.
func TestACommandKilledInTheMiddleOfAJoinIsFinishedByTheNextOne(t *testing.T) {
	for name, test := range map[string]struct {
		at    string
		after func(t *testing.T, here host)
	}{
		"with all the files there":    {at: "read-tree -i -m"},
		"with the index done":         {at: "update-ref -m xp: join HEAD"},
		"with a part of the files":    {at: "read-tree -i -m", after: func(t *testing.T, here host) { byHand(t, here.root, story, before) }},
		"with a new file still to do": {at: "read-tree -i -m", after: func(t *testing.T, here host) { here.remove(t, "sample/stories/S003.md") }},
		"with a number still to follow": {at: "read-tree -i -m", after: func(t *testing.T, here host) {
			byHand(t, here.root, "sample/stories/S002.md", dependingOn("b", "[3]"))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			here, there, remote := twoHosts(t)
			mustWrite(t, there.Store, "change", story, titled("from there"))
			mustWrite(t, there.Store, "create", "sample/stories/S003.md", titled("three from there"))
			there.mustExchange(t)
			mustWrite(t, here.Store, "create", "sample/stories/S003.md", titled("three from here"))
			mustWrite(t, here.Store, "change", "sample/stories/S002.md", dependingOn("b", "[3]"))
			byHand(t, here.root, "sample/stories/notes.md", "mine")
			t.Run("killed", func(t *testing.T) {
				gittest.BeforeGit(t, test.at, standin.KillTheCaller)
				if err := syncProcess(here, remote).Run(); err == nil {
					t.Fatal("the command was not killed")
				}
			})
			if here.has("sample/stories/S004.md") != true {
				t.Fatal("the command was killed before the folder changed")
			}
			if test.after != nil {
				test.after(t, here)
			}

			if err := here.Read(func(fs.FS) error { return nil }); err != nil {
				t.Fatal(err)
			}

			checkStatus(t, here.root, "?? acme/repo/sample/stories/notes.md\n")
			checkContent(t, here.root, story, titled("from there"))
			checkContent(t, here.root, "sample/stories/S003.md", titled("three from there"))
			checkContent(t, here.root, "sample/stories/S004.md", titled("three from here"))
			checkContent(t, here.root, "sample/stories/S002.md", dependingOn("b", "[4]"))
			here.mustSync(t)
			there.mustSync(t)
			checkContent(t, there.root, "sample/stories/S004.md", titled("three from here"))
		})
	}
}

func (h host) remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(filepath.Join(h.root, "acme/repo", path)); err != nil {
		t.Fatal(err)
	}
}

func TestACommandKilledInTheNetworkStepLeavesWhatTheNextOneGoesOnFrom(t *testing.T) {
	here, there, remote := twoHosts(t)
	for round := range 14 {
		number := 2*round + 3
		mustWrite(t, there.Store, "create", fmt.Sprintf("sample/stories/S%03d.md", number), titled("there"))
		mustWrite(t, there.Store, "change", story, titled(fmt.Sprint("there ", round)))
		there.mustSync(t)
		mustWrite(t, here.Store, "create", fmt.Sprintf("sample/stories/S%03d.md", number), titled(fmt.Sprint("here ", round)))
		process := syncProcess(here, remote)
		if err := process.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(10+round*20) * time.Millisecond)
		_ = process.Process.Kill()
		_ = process.Wait()

		here.mustSync(t)
		there.mustSync(t)

		checkSame(t, here, there)
		// Each record of each round is there, whatever its number.
		all := here.git(t, "grep", "-h", "^# here ", "HEAD")
		if got := len(strings.Split(all, "\n")); got != round+1 {
			t.Fatalf("after round %d there are %d records of this host, want %d:\n%s", round, got, round+1, all)
		}
		checkContent(t, here.root, story, titled(fmt.Sprint("there ", round)))
		for n := 1; n <= 2*round+4; n++ {
			if !here.has(fmt.Sprintf("sample/stories/S%03d.md", n)) {
				t.Fatalf("after round %d the number %d is of no record", round, n)
			}
		}
		if _, err := os.Stat(filepath.Join(here.root, ".git/xp-joining")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("what a killed command left is still there: %v", err)
		}
	}
}
