package tree_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

const (
	// The number that the handle of the lock has in the xp that starts the process, then |, then the path of the lock.
	lockToLookFor = "TREE_TEST_LOCK_TO_LOOK_FOR"
	holds         = "holds the lock: "
)

// A handle that a process inherits has in it the number that it has in the one that started it. The process says
// whether that number is, among its own handles, the file of the lock: it looks at nothing of another process.
func TestLockHandleProcess(t *testing.T) {
	number, path, told := strings.Cut(os.Getenv(lockToLookFor), "|")
	if !told {
		t.Skip("run only by the tests that need another process")
	}
	handle, err := strconv.ParseUint(number, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	// The number is asked about before the lock is opened here by its path: where it was not handed, the number is
	// free, and Windows may give it to the handle that this process opens, which would then be the lock.
	var inherited, opened windows.ByHandleFileInformation
	isAFile := windows.GetFileInformationByHandle(windows.Handle(handle), &inherited) == nil
	named, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = named.Close() }()
	if err := windows.GetFileInformationByHandle(windows.Handle(named.Fd()), &opened); err != nil {
		t.Fatal(err)
	}
	// A number that is no handle here, or a handle of anything else, is not the lock.
	isTheLock := isAFile && inherited.VolumeSerialNumber == opened.VolumeSerialNumber &&
		inherited.FileIndexHigh == opened.FileIndexHigh && inherited.FileIndexLow == opened.FileIndexLow
	fmt.Println(holds + strconv.FormatBool(isTheLock))
}

// startedUnderTheLock runs, as the hooks of the records are run, a process that says whether it holds the lock.
func startedUnderTheLock(t *testing.T, held *os.File, path string, prepare func(*exec.Cmd)) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestLockHandleProcess$")
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d|%s", lockToLookFor, held.Fd(), path))
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	prepare(cmd)
	if err := tree.Run(cmd, tree.Kill); err != nil {
		t.Fatalf("the process ended with %v, and said:\n%s", err, said.String())
	}
	_, answer, found := strings.Cut(said.String(), holds)
	if !found {
		t.Fatalf("the process did not say whether it holds the lock; it said:\n%s", said.String())
	}
	answer, _, _ = strings.Cut(answer, "\n")
	return strings.TrimSpace(answer)
}

func TestAProgramStartedUnderTheLockOfXPIsNotHandedTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xp-lock")
	held, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if err := lock.Take(held, lock.Alone); err != nil {
		t.Fatal(err)
	}

	if got := startedUnderTheLock(t, held, path, func(cmd *exec.Cmd) { tree.HandLock(cmd, held) }); got != "false" {
		t.Errorf("a program started with HandLock and Run says %q of holding the lock of xp, want false", got)
	}

	// Handed on purpose, the same process finds it: so the answer above is not one that it gives of any handle.
	handed := func(cmd *exec.Cmd) {
		handle := windows.Handle(held.Fd())
		if err := windows.SetHandleInformation(handle, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			t.Fatal(err)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(handle)}}
	}
	if got := startedUnderTheLock(t, held, path, handed); got != "true" {
		t.Fatalf("a program that was handed the lock on purpose says %q of holding it, want true: this test cannot tell", got)
	}
}

// Windows has no way to ask a process to end.
func whenAskedToEnd(string) {}

func TestWhatAKilledXPStartedIsNotLeftAndItsLockIsFree(t *testing.T) {
	said, path := killedXP(t)

	said.checkNothingIsLeft(t, "xp was killed")
	waitForTheLock(t, path, "after xp was killed, with nothing that it started left")
}

func TestAProgramDoesNothingBeforeItIsInItsJob(t *testing.T) {
	ctx, reachTheLimit := context.WithCancel(context.Background())
	defer reachTheLimit()
	cmd := chain(ctx, 2)
	said := hear(t, cmd)
	saidBeforeTheJob := 0
	tree.BetweenStartAndJob(t, func() {
		time.Sleep(500 * time.Millisecond)
		saidBeforeTheJob = len(said.lines)
	})
	ended := make(chan error, 1)
	go func() { ended <- tree.Run(cmd, tree.Kill) }()
	said.waitUp(t, 2)
	reachTheLimit()
	_ = waitFor(t, ended, "the command that was cut")

	if saidBeforeTheJob != 0 {
		t.Errorf("in the half second before it was put in its job the program said %d lines, want it suspended until then", saidBeforeTheJob)
	}
	said.checkNothingIsLeft(t, "the limit")
}

func TestALimitReachedBeforeAProgramIsInItsJobStillEndsIt(t *testing.T) {
	ctx, reachTheLimit := context.WithCancel(context.Background())
	defer reachTheLimit()
	cmd := chain(ctx, 2)
	said := hear(t, cmd)
	tree.BetweenStartAndJob(t, func() {
		reachTheLimit()
		// The command is told of its limit by another goroutine.
		time.Sleep(200 * time.Millisecond)
	})

	if err := tree.Run(cmd, tree.Kill); err == nil {
		t.Error("Run() of a command whose limit came before its job = nil, want an error")
	}

	said.checkNothingIsLeft(t, "the limit")
}
