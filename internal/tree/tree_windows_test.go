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
	"unsafe"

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

const (
	// How the process that stands for xp starts its program.
	startsAProgram = "TREE_TEST_XP_STARTS_A_PROGRAM"
	beforeItsJob   = "under the lock, and is killed before the program is in the job of its command"
	byItself       = "by itself"
	asAnEditor     = "as an editor"
	inNoJobYet     = "started, and not yet in the job of its command"
)

// The process stands for an xp that started a program and is killed. As xp does before the first program that it
// calls, it puts itself in a job of its own.
func TestXPInItsOwnJobProcess(t *testing.T) {
	how := os.Getenv(startsAProgram)
	if how == "" {
		t.Skip("run only by the tests that need another process")
	}
	tree.EndWithXP()
	started := chain(context.Background(), 1)
	started.Stdout = os.Stdout
	switch how {
	case beforeItsJob:
		tree.BetweenStartAndJob(t, func() {
			fmt.Println(inNoJobYet)
			// The test kills this process here.
			time.Sleep(time.Minute)
		})
		_ = tree.Run(started, tree.NoLimit)
	case asAnEditor:
		tree.OutliveXP(started)
		_ = started.Run()
	default:
		_ = started.Run()
	}
}

func xpInItsOwnJob(t *testing.T, how string) (*exec.Cmd, *heard) {
	t.Helper()
	xp := exec.Command(os.Args[0], "-test.run=^TestXPInItsOwnJobProcess$")
	xp.Env = append(os.Environ(), startsAProgram+"="+how)
	said := hear(t, xp)
	if err := xp.Start(); err != nil {
		t.Fatal(err)
	}
	return xp, said
}

func kill(t *testing.T, xp *exec.Cmd) {
	t.Helper()
	if err := xp.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = xp.Wait()
}

// The program was started suspended, and nobody is left to resume it: outside every job it would stay for good, a
// git that never ran and that the next commands find among the processes.
func TestAProgramThatAKilledXPHadNotYetPutInTheJobOfItsCommandEndsWithIt(t *testing.T) {
	xp, said := xpInItsOwnJob(t, beforeItsJob)
	said.next(t, inNoJobYet)

	kill(t, xp)

	said.checkNothingIsLeft(t, "xp was killed between the start of a program and the job of its command")
}

func TestAProgramThatXPStartsWithNoJobOfACommandEndsWithItToo(t *testing.T) {
	xp, said := xpInItsOwnJob(t, byItself)
	said.waitUp(t, 1)

	kill(t, xp)

	said.checkNothingIsLeft(t, "xp was killed with a program that it had started by itself")
}

func TestAnEditorGoesOnAfterAnXPThatEnded(t *testing.T) {
	xp, said := xpInItsOwnJob(t, asAnEditor)
	said.waitUp(t, 1)

	kill(t, xp)

	if !said.isLeft(2 * time.Second) {
		t.Error("the program that xp started as an editor ended with xp, want it to go on")
	}
}

func ofTheJobOfThisProcess[Answer any](t *testing.T, what int32) Answer {
	t.Helper()
	var answer Answer
	// With no job named, Windows answers of the one that the process that asks is in: the innermost, when a job is
	// inside another.
	err := windows.QueryInformationJobObject(0, what, uintptr(unsafe.Pointer(&answer)), uint32(unsafe.Sizeof(answer)), nil)
	if err != nil {
		t.Fatalf("Windows does not answer of the job of this process, which may be in none: %v", err)
	}
	return answer
}

// This test and the ones after it put the process of the tests itself in the job of xp, as the first command of xp
// does to xp. The others prove the same inside it: what they wait to end is ended by the job of its command or by the
// one of the process that stands for xp, never by this one, which lasts as long as the tests.
func TestXPIsInAJobThatEndsWithItAndThatAProgramMayLeave(t *testing.T) {
	tree.EndWithXP()

	limits := ofTheJobOfThisProcess[windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION](t, windows.JobObjectExtendedLimitInformation)
	flags := limits.BasicLimitInformation.LimitFlags
	if flags&windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE == 0 {
		t.Errorf("the job that xp is in has the limits %#x, want it to end what is in it when xp ends", flags)
	}
	if flags&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK == 0 {
		t.Errorf("the job that xp is in has the limits %#x, want it to let a program out, as an editor is", flags)
	}
}

// x/sys has no name for what Windows counts of a job, of which only the processes that it ever had are read here.
type countedOfAJob struct {
	_        [4]int64
	_        uint32
	everInIt uint32
	_        [2]uint32
}

// Every command of xp asks for the job, and each new one would be a job inside the one before.
func TestXPIsPutInItsJobOnlyOnce(t *testing.T) {
	tree.EndWithXP()
	// A program is born in the job of who starts it, so the job of xp has had this process and that one, and a job
	// that xp were put in after it would have had this process alone.
	if err := exec.Command(os.Args[0], "-test.run=^$").Run(); err != nil {
		t.Fatal(err)
	}
	everInIt := func() uint32 {
		return ofTheJobOfThisProcess[countedOfAJob](t, windows.JobObjectBasicAccountingInformation).everInIt
	}
	before := everInIt()
	if before < 2 {
		t.Fatalf("the job of xp has had %d processes after xp started one, want at least 2: this test cannot tell", before)
	}

	tree.EndWithXP()

	if after := everInIt(); after < before {
		t.Errorf("after EndWithXP was called again, the job that xp is in has had %d processes, and the one before had %d; want xp still in that one", after, before)
	}
}

func TestWhatIsToOutliveXPLeavesItsJobAndIsOtherwiseStartedAsItWasToBe(t *testing.T) {
	bare := exec.Command(os.Args[0], "-test.run=^$")
	tree.OutliveXP(bare)
	if bare.SysProcAttr == nil || bare.SysProcAttr.CreationFlags != windows.CREATE_BREAKAWAY_FROM_JOB {
		t.Fatalf("a command that is to outlive xp is started with %+v, want only that it leaves the job of xp", bare.SysProcAttr)
	}
	// Windows refuses to start a program that asks to leave a job that does not let it.
	if err := bare.Run(); err != nil {
		t.Errorf("Run() of a command that is to outlive xp = %v, want it started", err)
	}

	told := exec.Command(os.Args[0])
	told.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	tree.OutliveXP(told)
	want := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB)
	if told.SysProcAttr.CreationFlags != want || !told.SysProcAttr.HideWindow {
		t.Errorf("a command told how to start, and that is to outlive xp, is started with %+v, want what it was told and that it leaves the job of xp", told.SysProcAttr)
	}
}
