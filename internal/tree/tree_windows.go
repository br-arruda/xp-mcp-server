package tree

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Run runs the command and waits for it, as its own Run does. With a limit, the command is one of
// exec.CommandContext. All that it starts is in a Job Object that only xp holds, which ends whole at the limit,
// and which Windows closes when xp ends, killed or not, ending what is in it. Killing the program alone would
// leave what it started: the git of the PATH is itself a program that starts git. Windows has no way to ask a
// tree to end, so AskThenKill does here what Kill does.
func Run(cmd *exec.Cmd, limit Limit) error {
	job, err := newJob(0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(job) }()
	var cut atomic.Bool
	end := func() error {
		cut.Store(true)
		return windows.TerminateJobObject(job, 1)
	}
	if limit != NoLimit {
		cmd.Cancel = end
		// What holds the output of the program open after it ended is not waited for.
		cmd.WaitDelay = time.Second
	}
	// Go has no way to start a program inside the job of its command, and one that ran before it was put there
	// could start another, which the end of that job would not reach.
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		return err
	}
	beforeTheJob()
	err = putIn(job, cmd.Process)
	if err == nil {
		err = resume(cmd.Process.Pid)
	}
	// The limit may have come while the program was not yet in this job, where the end of the job did not reach it.
	if err != nil || cut.Load() {
		_ = errors.Join(end(), cmd.Process.Kill())
	}
	return errors.Join(err, cmd.Wait())
}

// A test stands here, where the program was started and is not yet in the job of its command.
var beforeTheJob = func() {}

// Every command asks for the job of xp, so it is made once; Windows may refuse it, and a program is told to leave it
// only where xp is in it.
var ofXP struct {
	sync.Once
	in bool
}

// EndWithXP puts xp itself in a job that only it holds, once. A program is born in the job of who starts it, so
// from then on Windows ends with xp, killed or not, what xp starts, also what it could not yet put in the job of
// a command: such a program was started suspended, and with nobody left to resume it, it would stay for good, a git
// that never ran and that a later command that meets a lock left behind would find among the processes. The job of a
// command is inside this one. Where Windows refuses it, all is as it was without it.
func EndWithXP() {
	ofXP.Do(func() {
		job, err := newJob(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK)
		if err != nil {
			return
		}
		if windows.AssignProcessToJobObject(job, windows.CurrentProcess()) != nil {
			_ = windows.CloseHandle(job)
			return
		}
		// The handle is never closed: Windows closes it when xp ends, which is what ends the job.
		ofXP.in = true
	})
}

// OutliveXP has the command start outside the job of xp. An editor may be a window that the person keeps open, with
// other files in it, after xp ended.
func OutliveXP(cmd *exec.Cmd) {
	EndWithXP()
	// Without its own job xp may be in one that forbids leaving, where Windows refuses to start a program that asks to.
	if !ofXP.in {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_BREAKAWAY_FROM_JOB
}

func newJob(more uint32) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | more},
	}
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		return 0, errors.Join(err, windows.CloseHandle(job))
	}
	return job, nil
}

func putIn(job windows.Handle, process *os.Process) error {
	var refused error
	err := process.WithHandle(func(handle uintptr) {
		refused = windows.AssignProcessToJobObject(job, windows.Handle(handle))
	})
	return errors.Join(err, refused)
}

// resume looks for the thread among those of the whole system, because Go keeps to itself the one that it got
// when it started the program.
func resume(pid int) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	left := errors.New("the program was started suspended, and no thread of it was found to resume")
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != uint32(pid) {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		_, err = windows.ResumeThread(thread)
		if err = errors.Join(err, windows.CloseHandle(thread)); err != nil {
			return err
		}
		left = nil
	}
	return left
}

// HandLock hands nothing. A lock of Windows is of the process that took it, and a program is started there with
// no file but its three standard ones. What stands for it is that nothing that Run starts outlives xp.
func HandLock(*exec.Cmd, *os.File) {}
