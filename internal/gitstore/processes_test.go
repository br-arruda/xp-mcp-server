package gitstore_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const (
	writerRoot = "GITSTORE_TEST_ROOT"
	// Whether the hooks were accepted.
	writerHooks = "GITSTORE_TEST_HOOKS"
)

func TestWriterProcess(t *testing.T) {
	root := os.Getenv(writerRoot)
	if root == "" {
		t.Skip("run only by the tests that need another process")
	}
	store := gitstore.New(root, "acme/repo", "").Doing("xp edit").WithHooks(os.Getenv(writerHooks) != "")
	name, _, _ := strings.Cut(os.Getenv("GITSTORE_TEST_WRITES"), ":")
	_, count, _ := strings.Cut(os.Getenv("GITSTORE_TEST_WRITES"), ":")
	writes, err := strconv.Atoi(count)
	if err != nil {
		t.Fatal(err)
	}
	for n := range writes {
		line := fmt.Sprintf("- %s %d\n", name, n)
		plan := func(tree fs.FS) (gitstore.Change, error) {
			if path, moves := strings.CutPrefix(name, "move "); moves {
				return moveToTheOther(tree, path, line)
			}
			var change gitstore.Change
			for _, path := range []string{story, "sample/it01/S002.md"} {
				content, err := fs.ReadFile(tree, path)
				if err != nil {
					return change, err
				}
				change.Files = append(change.Files, records.File{Path: path, Content: append(content, line...)})
			}
			change.Message = line
			return change, nil
		}
		if err := store.Write("sample", plan, noAnswer); err != nil {
			t.Fatal(err)
		}
		fmt.Print("written " + line)
	}
}

// The path is the one of the file of the record inside the iteration where it is now.
func moveToTheOther(tree fs.FS, file, line string) (gitstore.Change, error) {
	file, _, _ = strings.Cut(file, " ")
	from, to := "sample/it01/", "sample/it02/"
	content, err := fs.ReadFile(tree, from+file)
	if errors.Is(err, fs.ErrNotExist) {
		from, to = to, from
		content, err = fs.ReadFile(tree, from+file)
	}
	moved, _, _ := strings.Cut(file, "/")
	return gitstore.Change{
		Message: line, Moves: []records.Move{{From: from + moved, To: to + moved}},
		Files: []records.File{{Path: to + file, Content: append(content, line...)}},
	}, err
}

func writerProcess(root, name string, writes int) (*exec.Cmd, *bytes.Buffer) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestWriterProcess$")
	cmd.Env = append(os.Environ(), writerRoot+"="+root, fmt.Sprintf("GITSTORE_TEST_WRITES=%s:%d", name, writes))
	inAGroupOfItsOwn(cmd)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	return cmd, &output
}

func accepted(output string) []string {
	var lines []string
	for lined := bufio.NewScanner(strings.NewReader(output)); lined.Scan(); {
		if line, isWrite := strings.CutPrefix(lined.Text(), "written "); isWrite {
			lines = append(lines, line)
		}
	}
	return lines
}

func checkHolds(t *testing.T, root string, lines []string) {
	t.Helper()
	for _, path := range []string{story, "sample/it01/S002.md"} {
		content, err := os.ReadFile(filepath.Join(root, "acme/repo", path))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range lines {
			if strings.Count(string(content), line+"\n") != 1 {
				t.Errorf("%s does not hold %q once", path, line)
			}
		}
	}
	checkStatus(t, root, "")
	gittest.Git(t, root, "fsck", "--strict")
}

func TestProcessesThatWriteAtOnceLoseNothing(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	const each = 15
	var lines []string
	first, firstOutput := writerProcess(root, "first", each)
	second, secondOutput := writerProcess(root, "second", each)

	if err := errors.Join(first.Start(), second.Start(), first.Wait(), second.Wait()); err != nil {
		t.Fatalf("a writer failed: %v\n%s\n%s", err, firstOutput, secondOutput)
	}

	lines = append(accepted(firstOutput.String()), accepted(secondOutput.String())...)
	if len(lines) != 2*each {
		t.Errorf("%d writes were accepted, want %d", len(lines), 2*each)
	}
	checkHolds(t, root, lines)
	if count := len(commits(t, root)); count != 5+2*each {
		t.Errorf("%d commits, want one for each write, the one of the rules and no other", count)
	}
}

func TestACommandKilledAtAnyMomentLosesNothingAndTheNextOneGoesOn(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	var lines []string
	for round := range 25 {
		lines = append(lines, writeUntilKilled(t, root, fmt.Sprint("round ", round, " line"), round%2 == 0, round == 0)...)
	}

	mustWrite(t, store, "the next one", "sample/project.md", "---\nlanguage:\n---\n")

	if len(lines) == 0 {
		t.Fatal("no write was accepted before its process was killed")
	}
	checkHolds(t, root, lines)
}

// It answers what was written before the kill, which comes at any moment, or at any one after a write was
// accepted.
func writeUntilKilled(t *testing.T, root, name string, alone, afterOne bool) []string {
	t.Helper()
	process, _ := writerProcess(root, name, 1000)
	said := filepath.Join(t.TempDir(), "said")
	output, err := os.Create(said)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = output.Close() }()
	process.Stdout, process.Stderr = output, output
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	if afterOne {
		waitUntil(t, "a write is accepted", func() bool { return len(accepted(contentOf(t, said))) > 0 })
	}
	time.Sleep(time.Duration(10+rand.IntN(60)) * time.Millisecond)
	if alone {
		if err := process.Process.Kill(); err != nil {
			t.Fatal(err)
		}
	} else {
		killWithAllThatItStarted(t, process)
	}
	_ = process.Wait()
	all := contentOf(t, said)
	if strings.Contains(all, "FAIL") {
		t.Fatalf("a command refused to go on from what the killed one left:\n%s", all)
	}
	// The next command would wait for the lock of a git that was killed to grow old.
	for _, pattern := range []string{"*.lock", "refs/heads/*.lock"} {
		locks, err := filepath.Glob(filepath.Join(root, ".git", pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, lock := range locks {
			then := time.Now().Add(-time.Hour)
			if err := os.Chtimes(lock, then, then); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
		}
	}
	return accepted(all)
}

func contentOf(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestAMoveKilledAtAnyMomentLeavesTheRecordWholeInOnePlaceAndTheNextCommandGoesOn(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	byHand(t, root, "sample/it01/S002.md", before)
	byHand(t, root, "sample/it01/K003/README.md", spikeText)
	byHand(t, root, "sample/it01/K003/main.go", "package main")
	mustWrite(t, store, "change", story, before+"more\n")
	rounds := 24
	if asked, err := strconv.Atoi(os.Getenv("GITSTORE_TEST_ROUNDS")); err == nil {
		rounds = asked
	}
	lines := map[string][]string{}
	for round := range rounds {
		file := []string{"S002.md", "K003/README.md"}[round%2]
		if round%4 > 1 {
			moveByHand(t, store, strings.TrimSuffix(file, "/README.md"))
		}
		lines[file] = append(lines[file], writeUntilKilled(t, root, fmt.Sprint("move ", file, " round ", round), round%8 < 4, round < 2)...)
	}

	mustWrite(t, store, "the next one", story, before)

	for file, written := range lines {
		found, err := filepath.Glob(store.Path("sample", "it*", file))
		if err != nil || len(found) != 1 {
			t.Fatalf("%s is in %v (%v), want it in one iteration", file, found, err)
		}
		content, err := os.ReadFile(found[0])
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range written {
			if strings.Count(string(content), line+"\n") != 1 {
				t.Errorf("%s does not hold %q once", file, line)
			}
		}
		if len(written) == 0 {
			t.Errorf("no move of %s was accepted before its process was killed", file)
		}
	}
	if found, _ := filepath.Glob(store.Path("sample", "it*", "K003", "main.go")); len(found) != 1 {
		t.Errorf("the code of the spike is in %v, want it in one place", found)
	}
	checkStatus(t, root, "")
	gittest.Git(t, root, "fsck", "--strict")
}

func moveByHand(t *testing.T, store gitstore.Store, name string) {
	t.Helper()
	from, to := store.Path("sample/it01", name), store.Path("sample/it02", name)
	if _, err := os.Stat(from); errors.Is(err, fs.ErrNotExist) {
		from, to = to, from
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	waitUntil(t, path+" appears", func() bool {
		_, err := os.Stat(path)
		return err == nil
	})
}

func waitUntil(t *testing.T, what string, happened func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); !happened(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("after a minute, it is not yet that %s", what)
		}
	}
}

func TestAWriteThatMeetsAnotherGitIsDoneAgain(t *testing.T) {
	for name, meets := range map[string]func(t *testing.T, call *standin.Call, root string) standin.Then{
		"its lock on the index": func(t *testing.T, _ *standin.Call, root string) standin.Then {
			lock := filepath.Join(root, ".git", "index.lock")
			if err := os.WriteFile(lock, nil, 0o600); err != nil {
				t.Error(err)
			}
			time.AfterFunc(100*time.Millisecond, func() { _ = os.Remove(lock) })
			return standin.GoOn
		},
		"its commit": func(_ *testing.T, call *standin.Call, _ string) standin.Then {
			return standin.Fail("fatal: cannot lock ref 'HEAD': is at 1 but expected 2\n", 1)(call)
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			var met atomic.Bool
			beforeTheCommitOfXP(t, func(call *standin.Call) standin.Then {
				if met.Swap(true) {
					return standin.GoOn
				}
				return meets(t, call, root)
			})

			mustWrite(t, store, "change", story, before+"more\n")

			checkCommits(t, root, "change M "+story, "create story A "+story)
			checkStatus(t, root, "")
		})
	}
}

func TestAReadDoesNotSeeAWriteThatGitStillRefuses(t *testing.T) {
	store, _ := sample(t)
	started := filepath.Join(t.TempDir(), "started")
	beforeTheCommitOfXP(t, func(call *standin.Call) standin.Then {
		standin.Touch(started)(call)
		call.Sleep(300 * time.Millisecond)
		return standin.Exit(1)
	})
	refused := make(chan error)
	go func() { refused <- write(store, "refused", story, "by xp") }()
	waitForFile(t, started)

	var read []byte
	err := store.Read(func(tree fs.FS) (err error) {
		read, err = fs.ReadFile(tree, story)
		return err
	})

	if err != nil || string(read) != before {
		t.Errorf("Read() = %q (%v), want what was there before the write", read, err)
	}
	if <-refused == nil {
		t.Error("Write() error = nil, want the failure of git")
	}
}

func TestTheLockOfAGitThatIsStillRunningIsLeftToIt(t *testing.T) {
	store, root := sample(t)
	done := filepath.Join(t.TempDir(), "done")
	editor := standin.Program(t, filepath.Join(t.TempDir(), "editor"), func(call *standin.Call) standin.Then {
		for _, err := os.Stat(done); err != nil && call.Sleep(20*time.Millisecond); _, err = os.Stat(done) {
		}
		if err := os.WriteFile(call.Path(call.Args[len(call.Args)-1]), []byte("by a person\n"), 0o600); err != nil {
			t.Error(err)
		}
		return standin.Exit(0)
	})
	byHand(t, root, "sample/it01/notes.md", "mine")
	gittest.Git(t, root, "add", "--all")
	person := exec.Command("git", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--all")
	// Git hands the editor to a shell, which takes the other slash of a path of Windows for an escape.
	person.Dir, person.Env = root, append(os.Environ(), "GIT_EDITOR="+filepath.ToSlash(editor))
	if err := person.Start(); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, ".git", "index.lock")
	waitForFile(t, lock)
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, then, then); err != nil {
		t.Fatal(err)
	}
	gitstore.WaitForGitOnly(t, 100*time.Millisecond)

	refused := write(store, "change", story, before+"more\n")
	_, left := os.Stat(lock)
	if err := errors.Join(os.WriteFile(done, nil, 0o600), person.Wait()); err != nil {
		t.Fatal(err)
	}
	after := write(store, "change", story, before+"more\n")

	if refused == nil || !strings.Contains(refused.Error(), "at work in "+root) || left != nil {
		t.Errorf("Write() while the person commits error = %v and the lock %v, want it refused and the lock left", refused, left)
	}
	if after != nil {
		t.Errorf("Write() after the person finished error = %v", after)
	}
	checkCommits(t, root, "change M "+story, "by a person A sample/it01/notes.md")
}

// aGitAtWorkIn starts a git that works in the folder of a repository and holds no lock, until the function it answers or
// the end of the test.
func aGitAtWorkIn(t *testing.T, root string) (git *exec.Cmd, end func()) {
	t.Helper()
	git = exec.Command("git", "cat-file", "--batch")
	git.Dir = root
	return git, putToWork(t, git)
}

// putToWork starts a git cat-file --batch and has it answer once, since one that finds no repository ends at once and
// proves nothing.
func putToWork(t *testing.T, git *exec.Cmd) (end func()) {
	t.Helper()
	input, errOfInput := git.StdinPipe()
	output, errOfOutput := git.StdoutPipe()
	if err := errors.Join(errOfInput, errOfOutput, git.Start()); err != nil {
		t.Fatal(err)
	}
	// A git that runs another git, as the one of the PATH on Windows, ends with it only once its input ends.
	end = sync.OnceFunc(func() {
		_ = input.Close()
		_ = git.Wait()
	})
	t.Cleanup(end)
	_, err := io.WriteString(input, "none\n")
	answer, errOfAnswer := bufio.NewReader(output).ReadString('\n')
	if err := errors.Join(err, errOfAnswer); err != nil || answer != "none missing\n" {
		t.Fatalf("%v in %s answered %q (%v), so it is not at work there", git.Args, git.Dir, answer, err)
	}
	return end
}

func TestOnWindowsTheLockIsTakenAwayWhenNoGitRunsWhatEverElseRuns(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := sample(t)
	// Where xp looked at the folder of each git, this one would keep the lock.
	aGitAtWorkIn(t, root)
	// The last two are the names that ps gives on macOS to a git that ended and was not waited for.
	gitstore.RunningAre(t, map[uint32]string{4: "System", 812: "Code.exe", 990: "git-credential-manager.exe", 1203: "xp.exe", 1310: "(git)", 1311: "<defunct>"})
	gitstore.WaitForGitOnly(t, 100*time.Millisecond)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")

	checkCommits(t, root, "change M "+story)
	checkStatus(t, root, "")
}

func TestOnWindowsAGitThatRunsIsWaitedForAndThenNamedByItsNameAndNumber(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := sample(t)
	gitstore.RunningAre(t, map[uint32]string{812: "Code.exe", 4242: "git.exe", 5150: "GIT.EXE"})
	const limit = 300 * time.Millisecond
	gitstore.WaitForGitOnly(t, limit)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)

	began := time.Now()
	err := write(store, "change", story, before+"more\n")
	waited := time.Since(began)

	if err == nil {
		t.Fatal("Write() error = nil, want it refused while a git runs")
	}
	for _, want := range []string{"at work in " + root, lock, "git.exe (process 4242)", "GIT.EXE (process 5150)", "end it"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Write() error = %v, want it to say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "Code.exe") {
		t.Errorf("Write() error = %v, want no program named that is not git", err)
	}
	if waited < limit {
		t.Errorf("Write() refused after %v, want it to wait for the git %v first", waited, limit)
	}
	if _, left := os.Stat(lock); left != nil {
		t.Errorf("the lock of the git that runs is gone (%v), want it left", left)
	}
}

func TestOnWindowsTheRefusalSaysWhoStartedEachGitThatRunsOrThatItNoLongerRuns(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := sample(t)
	gitstore.RunningAre(t, map[uint32]string{812: "Code.exe", 4242: "git.exe", 5150: "git.exe"})
	gitstore.StartedBy(t, map[uint32]uint32{4242: 812, 5150: 77})
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	err := write(store, "change", story, before+"more\n")

	if err == nil {
		t.Fatal("Write() error = nil, want it refused while a git runs")
	}
	for _, want := range []string{
		"git.exe (process 4242), started by Code.exe (process 812)",
		"git.exe (process 5150), started by process 77, which no longer runs",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Write() error = %v, want it to say %q", err, want)
		}
	}
}

func TestOnWindowsAGitThatEndsAtTheLimitLeavesItsLockToBeTakenAwayAndNoRefusalWithoutAName(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	store, root := sample(t)
	gitstore.RunningUntilAsked(t, 4242, "git.exe", 1)
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")

	checkCommits(t, root, "change M "+story)
	checkStatus(t, root, "")
}

func TestWhereTheSystemDoesNotSayWhereAGitWorksEachThatRunsIsNamedWithWhoStartedIt(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	gitstore.WhereAGitWorksIsNotSaid(t)
	store, root := sample(t)
	gitstore.RunningAre(t, map[uint32]string{1: "launchd", 812: "Code Helper", 990: "git-credential-osxkeychain", 4242: "git", 5150: "git", 6001: "git"})
	gitstore.StartedBy(t, map[uint32]uint32{812: 1, 990: 4242, 4242: 812, 5150: 77, 6001: 1})
	gitstore.WaitForGitOnly(t, 0)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, time.Minute)

	err := write(store, "change", story, before+"more\n")

	want := "another git may be at work in " + root + ", which holds " + lock + ", so nothing was changed; xp does not look where a git " +
		"works, and these run now: git (process 4242), started by Code Helper (process 812); git (process 5150), started by process 77, " +
		"which no longer runs; git (process 6001), started by a process that no longer runs, or by launchd (process 1). If one of them " +
		"works in these records, let it finish, such as a commit that waits in an editor, or end it, and try again"
	if err == nil || err.Error() != want {
		t.Errorf("Write() error = %v, want %q", err, want)
	}
	if _, left := os.Stat(lock); left != nil {
		t.Errorf("the lock is gone (%v), want it left to the git that may hold it", left)
	}
}

func TestWhereTheSystemDoesNotSayWhereAGitWorksOneThatEndsAtTheLimitLeavesItsLockToBeTakenAway(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	gitstore.WhereAGitWorksIsNotSaid(t)
	store, root := sample(t)
	gitstore.RunningUntilAsked(t, 4242, "git", 1)
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(root, ".git", "index.lock"), time.Minute)

	mustWrite(t, store, "change", story, before+"more\n")

	checkCommits(t, root, "change M "+story)
}

func TestWhereTheSystemDoesNotSayWhereAGitWorksALockThatWasJustTakenIsLeftAlsoWhenNoGitIsFound(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	gitstore.WhereAGitWorksIsNotSaid(t)
	store, root := sample(t)
	gitstore.RunningAre(t, map[uint32]string{1: "launchd"})
	gitstore.WaitForGitOnly(t, 0)
	lock := filepath.Join(root, ".git", "index.lock")
	leaveLock(t, lock, 0)

	err := write(store, "change", story, before+"more\n")

	if err == nil || !strings.Contains(err.Error(), "holds "+lock+", so nothing was changed; try again") {
		t.Errorf("Write() error = %v, want it refused with the lock named", err)
	}
	if _, left := os.Stat(lock); left != nil {
		t.Errorf("the lock is gone (%v), want it left", left)
	}
}

func TestAGitAtWorkDuringTheExchangeDoesNotDenyTheWriteThatWasRecorded(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	gitstore.WhereAGitWorksIsNotSaid(t)
	here, _, _ := twoHosts(t)
	mustWrite(t, here.Store, "change", story, titled("from here"))
	gitstore.RunningAre(t, map[uint32]string{4242: "git"})
	gitstore.WaitForGitOnly(t, 0)
	leaveLock(t, filepath.Join(here.root, ".git", "index.lock"), time.Minute)

	out := here.Exchange()

	checkSays(t, out, 1, "git (process 4242)", "so what was not exchanged with the remote yet waits", "or end it, and run xp sync")
	if strings.Contains(out.Reason, "nothing was") || strings.Contains(out.Reason, "try again") {
		t.Errorf("Exchange() = %+v, want nothing that denies the write", out)
	}
}
