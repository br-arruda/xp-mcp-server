//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// hang <pid-file> [anything]: what stands for an ssh that never answers.
func hang(args []string) {
	note(args[0], "hang")
	time.Sleep(2 * time.Minute)
}

func note(pidFile, name string) {
	file := must(os.OpenFile(pidFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600))
	must(fmt.Fprintf(file, "%d\n", os.Getpid()))
	_ = file.Close()
	_ = name
}

// spawn <depth> <pid-file>: a chain of processes that ends in one that hangs.
func spawn(args []string) {
	var depth int
	must(fmt.Sscan(args[0], &depth))
	child := exec.Command(self(), "hang", args[1])
	if depth > 1 {
		child = exec.Command(self(), "spawn", fmt.Sprint(depth-1), args[1])
	}
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	_ = child.Run()
}

type process struct {
	pid, parent uint32
	name        string
}

func processes() map[uint32]process {
	snapshot := must(windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0))
	defer func() { _ = windows.CloseHandle(snapshot) }()
	all := map[uint32]process{}
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		all[entry.ProcessID] = process{entry.ProcessID, entry.ParentProcessID, windows.UTF16ToString(entry.ExeFile[:])}
	}
	return all
}

func descendants(root uint32) []process {
	all, found := processes(), []process{}
	for wanted := []uint32{root}; len(wanted) > 0; wanted = wanted[1:] {
		for _, one := range all {
			if one.parent == wanted[0] && one.pid != root {
				found = append(found, one)
				wanted = append(wanted, one.pid)
			}
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].pid < found[j].pid })
	return found
}

func alive(pid uint32) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	state, _ := windows.WaitForSingleObject(handle, 0)
	return state == uint32(windows.WAIT_TIMEOUT)
}

func newJob() windows.Handle {
	job := must(windows.CreateJobObject(nil, nil))
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	must(windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))))
	return job
}

func assign(job windows.Handle, pid int) error {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	return windows.AssignProcessToJobObject(job, handle)
}

// resume uses only what the documentation of Windows names: the threads of the process, one by one.
func resume(pid int) (resumed int) {
	snapshot := must(windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0))
	defer func() { _ = windows.CloseHandle(snapshot) }()
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != uint32(pid) {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			continue
		}
		if _, err := windows.ResumeThread(thread); err == nil {
			resumed++
		}
		_ = windows.CloseHandle(thread)
	}
	return resumed
}

type treeKind struct {
	name  string
	start func(pidFile string) *exec.Cmd
	// leaves is how many lines the pid file has once the whole tree is up.
	leaves int
}

func chainOfProbes(pidFile string) *exec.Cmd { return exec.Command(self(), "spawn", "2", pidFile) }

// gitWithSSH is git as xp calls it for the network, with an ssh that never answers.
func gitWithSSH(pidFile string) *exec.Cmd {
	ssh := fmt.Sprintf(`"%s" hang "%s"`, filepath.ToSlash(self()), filepath.ToSlash(pidFile))
	cmd := exec.Command("git", "-c", "core.sshCommand="+ssh, "-c", "ssh.variant=ssh", "ls-remote", "ssh://git@spike.invalid/nothing.git")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd
}

type method struct {
	name string
	// prepare runs before the start, started right after it, and cut is the cut itself.
	prepare func(cmd *exec.Cmd)
	started func(cmd *exec.Cmd) string
	cut     func(cmd *exec.Cmd) error
}

func tree() {
	var inJob int32
	done, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob").Call(uintptr(windows.CurrentProcess()), 0, uintptr(unsafe.Pointer(&inJob)))
	say(3, "the probe itself runs inside a job of the runner: %v (call returned %d, %v)", inJob != 0, done, err)
	for _, flags := range []struct {
		name  string
		value uint32
	}{{"none", 0}, {"CREATE_NO_WINDOW", windows.CREATE_NO_WINDOW}, {"DETACHED_PROCESS", windows.DETACHED_PROCESS},
		{"CREATE_NEW_PROCESS_GROUP", windows.CREATE_NEW_PROCESS_GROUP}} {
		cmd := exec.Command("git", "--version")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags.value}
		output, err := cmd.CombinedOutput()
		say(3, "git --version with creation flags %s -> %s %q", flags.name, errText(err), strings.TrimSpace(string(output)))
	}

	var job windows.Handle
	methods := []method{
		{name: "Process.Kill of the first process only", cut: func(cmd *exec.Cmd) error { return cmd.Process.Kill() }},
		{name: "taskkill /T /F /PID", cut: func(cmd *exec.Cmd) error {
			output, err := exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(cmd.Process.Pid)).CombinedOutput()
			fmt.Printf("    taskkill says: %s\n", strings.Join(strings.Fields(string(output)), " "))
			return err
		}},
		{name: "job assigned after the start, TerminateJobObject",
			started: func(cmd *exec.Cmd) string {
				job = newJob()
				return "assign: " + errText(assign(job, cmd.Process.Pid))
			},
			cut: func(*exec.Cmd) error {
				defer func() { _ = windows.CloseHandle(job) }()
				return windows.TerminateJobObject(job, 1)
			}},
		{name: "started suspended, job assigned, threads resumed, TerminateJobObject",
			prepare: func(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED} },
			started: func(cmd *exec.Cmd) string {
				job = newJob()
				err := assign(job, cmd.Process.Pid)
				return fmt.Sprintf("assign: %s, threads resumed: %d", errText(err), resume(cmd.Process.Pid))
			},
			cut: func(*exec.Cmd) error {
				defer func() { _ = windows.CloseHandle(job) }()
				return windows.TerminateJobObject(job, 1)
			}},
		{name: "started suspended, job assigned, threads resumed, the handle of the job closed (KILL_ON_JOB_CLOSE)",
			prepare: func(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED} },
			started: func(cmd *exec.Cmd) string {
				job = newJob()
				err := assign(job, cmd.Process.Pid)
				return fmt.Sprintf("assign: %s, threads resumed: %d", errText(err), resume(cmd.Process.Pid))
			},
			cut: func(*exec.Cmd) error { return windows.CloseHandle(job) }},
	}
	kinds := []treeKind{{"chain of three probes", chainOfProbes, 1}, {"git ls-remote with an ssh that hangs", gitWithSSH, 1}}
	folder := must(os.MkdirTemp("", "tree"))
	for k, kind := range kinds {
		for m, how := range methods {
			pidFile := filepath.Join(folder, fmt.Sprintf("pids-%d-%d", k, m))
			cmd := kind.start(pidFile)
			if how.prepare != nil {
				how.prepare(cmd)
			}
			if err := cmd.Start(); err != nil {
				say(3, "tree=%q method=%q -> could not start: %s", kind.name, how.name, errText(err))
				continue
			}
			setup := ""
			if how.started != nil {
				setup = how.started(cmd)
			}
			up := waitFor("the tree", 20*time.Second, func() bool { return exists(pidFile) })
			time.Sleep(200 * time.Millisecond)
			below := descendants(uint32(cmd.Process.Pid))
			names := []string{}
			for _, one := range below {
				names = append(names, fmt.Sprintf("%s(%d<-%d)", one.name, one.pid, one.parent))
			}
			started := time.Now()
			err := how.cut(cmd)
			dead := waitFor("the tree to end", 3*time.Second, func() bool {
				for _, one := range below {
					if alive(one.pid) {
						return false
					}
				}
				return !alive(uint32(cmd.Process.Pid))
			})
			took := time.Since(started)
			left := []string{}
			for _, one := range below {
				if alive(one.pid) {
					left = append(left, fmt.Sprintf("%s(%d)", one.name, one.pid))
					if survivor, err := os.FindProcess(int(one.pid)); err == nil {
						_ = survivor.Kill()
					}
				}
			}
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			say(3, "tree=%q method=%q up=%v %s below=%v cut=%s all-dead=%v after=%v survivors=%v",
				kind.name, how.name, up, setup, names, errText(err), dead, took.Round(time.Millisecond), left)
		}
	}

	pidFile := filepath.Join(folder, "pids-holder")
	holder := exec.Command(self(), "job-holder", pidFile)
	holder.Stdout, holder.Stderr = os.Stdout, os.Stderr
	must(0, holder.Start())
	up := waitFor("the tree of the holder of the job", 20*time.Second, func() bool { return exists(pidFile) })
	time.Sleep(200 * time.Millisecond)
	below := descendants(uint32(holder.Process.Pid))
	started := time.Now()
	_ = holder.Process.Kill()
	dead := waitFor("the tree to end", 3*time.Second, func() bool {
		for _, one := range below {
			if alive(one.pid) {
				return false
			}
		}
		return true
	})
	say(3, "the process that holds the job is killed (as an xp that is killed): up=%v below=%d all-dead=%v after=%v", up, len(below), dead, time.Since(started).Round(time.Millisecond))
	for _, one := range below {
		if survivor, err := os.FindProcess(int(one.pid)); err == nil {
			_ = survivor.Kill()
		}
	}
	_ = holder.Wait()

	// What xp does today: the context ends, Cancel cuts, and Wait must come back within WaitDelay.
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	pidFile = filepath.Join(folder, "pids-output")
	cmd := exec.CommandContext(ctx, self(), "spawn", "2", pidFile)
	cmd.Cancel = func() error { return cmd.Process.Kill() }
	cmd.WaitDelay = time.Second
	started = time.Now()
	_, err = cmd.Output()
	say(3, "Output() of a chain whose first process alone is killed at 2s, WaitDelay 1s -> %s after=%v", errText(err), time.Since(started).Round(time.Millisecond))
	killListed(pidFile)
}

// jobHolder <pid-file>: starts a chain inside a job that it holds, and waits to be killed.
func jobHolder(args []string) {
	job := newJob()
	cmd := chainOfProbes(args[0])
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	must(0, cmd.Start())
	must(0, assign(job, cmd.Process.Pid))
	resume(cmd.Process.Pid)
	time.Sleep(2 * time.Minute)
}
