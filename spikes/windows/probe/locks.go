//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	shared    = 0
	exclusive = windows.LOCKFILE_EXCLUSIVE_LOCK
	noWait    = windows.LOCKFILE_FAIL_IMMEDIATELY
)

func lockAt(file *os.File, flags uint32, high uint32) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &windows.Overlapped{OffsetHigh: high})
}

func lock(file *os.File, flags uint32) error { return lockAt(file, flags, 0) }

func unlock(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &windows.Overlapped{})
}

// holdLock is the other process: hold-lock <path> <ex|sh>[,ro][,far][,spawn] <ready-file>
func holdLock(args []string) {
	path, how, ready := args[0], args[1], args[2]
	flag := os.O_RDWR
	if strings.Contains(how, "ro") {
		flag = os.O_RDONLY
	}
	file := must(os.OpenFile(path, flag, 0o600))
	var flags, high uint32
	if strings.HasPrefix(how, "ex") {
		flags = exclusive
	}
	if strings.Contains(how, "far") {
		high = 0x7fffffff
	}
	must(0, lockAt(file, flags, high))
	if strings.Contains(how, "spawn") {
		child := exec.Command(self(), "hang", ready+".child")
		if strings.Contains(how, "inherit") {
			handle := windows.Handle(file.Fd())
			must(0, windows.SetHandleInformation(handle, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT))
			child.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(handle)}}
		}
		must(0, child.Start())
	}
	must(0, os.WriteFile(ready, []byte(fmt.Sprint(os.Getpid())), 0o600))
	time.Sleep(time.Minute)
}

type holder struct {
	cmd   *exec.Cmd
	ready string
}

func startHolder(path, how string) holder {
	ready := filepath.Join(filepath.Dir(path), fmt.Sprintf("ready-%d", time.Now().UnixNano()))
	cmd := exec.Command(self(), "hold-lock", path, how, ready)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	must(0, cmd.Start())
	waitFor("the holder of the lock", 10*time.Second, func() bool { return exists(ready) })
	return holder{cmd, ready}
}

func (h holder) kill() {
	_ = h.cmd.Process.Kill()
	_ = h.cmd.Wait()
}

// freedAfterKill measures from the kill itself, without waiting for the process, which is what another xp sees.
func freedAfterKill(file *os.File, h holder) string {
	started := time.Now()
	_ = h.cmd.Process.Kill()
	tries := 0
	freed := waitFor("the lock of a killed process", 5*time.Second, func() bool {
		tries++
		return lock(file, exclusive|noWait) == nil
	})
	took := time.Since(started)
	_ = h.cmd.Wait()
	if freed {
		_ = unlock(file)
	}
	return fmt.Sprintf("freed=%v after=%v tries=%d", freed, took.Round(10*time.Microsecond), tries)
}

func locks() {
	folder := must(os.MkdirTemp("", "locks"))
	path := filepath.Join(folder, "xp-lock")
	must(0, os.WriteFile(path, nil, 0o600))
	mine := must(os.OpenFile(path, os.O_RDWR, 0o600))

	one := startHolder(path, "ex")
	say(2, "held=exclusive-by-another try=exclusive,nowait -> %s", errText(lock(mine, exclusive|noWait)))
	say(2, "held=exclusive-by-another try=shared,nowait -> %s", errText(lock(mine, shared|noWait)))
	say(2, "held=exclusive-by-another holder-killed -> %s", freedAfterKill(mine, one))

	first, second := startHolder(path, "sh"), startHolder(path, "sh")
	say(2, "held=shared-by-two try=shared,nowait -> %s", errText(lock(mine, shared|noWait)))
	_ = unlock(mine)
	say(2, "held=shared-by-two try=exclusive,nowait -> %s", errText(lock(mine, exclusive|noWait)))
	first.kill()
	say(2, "held=shared-by-one-of-two-after-kill try=exclusive,nowait -> %s", errText(lock(mine, exclusive|noWait)))
	say(2, "held=shared-by-another holder-killed -> %s", freedAfterKill(mine, second))

	readOnly := startHolder(path, "sh,ro")
	say(2, "held=shared-on-a-read-only-handle try=exclusive,nowait -> %s", errText(lock(mine, exclusive|noWait)))
	readOnly.kill()
	onlyRead := must(os.OpenFile(path, os.O_RDONLY, 0))
	say(2, "handle=read-only try=shared,nowait -> %s", errText(lock(onlyRead, shared|noWait)))
	_ = unlock(onlyRead)
	say(2, "handle=read-only try=exclusive,nowait -> %s", errText(lock(onlyRead, exclusive|noWait)))
	_ = unlock(onlyRead)

	waiting := startHolder(path, "ex")
	started, got := time.Now(), make(chan error, 1)
	go func() { got <- lock(mine, exclusive) }()
	time.Sleep(300 * time.Millisecond)
	select {
	case err := <-got:
		say(2, "held=exclusive-by-another try=exclusive,waiting -> returned before the holder ended: %s", errText(err))
	default:
		_ = waiting.cmd.Process.Kill()
		err := <-got
		say(2, "held=exclusive-by-another try=exclusive,waiting -> %s after=%v (the holder was killed at 300ms)", errText(err), time.Since(started).Round(time.Millisecond))
	}
	_ = waiting.cmd.Wait()
	_ = unlock(mine)

	other := must(os.OpenFile(path, os.O_RDWR, 0o600))
	must(0, lock(mine, exclusive|noWait))
	say(2, "same-process other-handle held=exclusive try=exclusive,nowait -> %s", errText(lock(other, exclusive|noWait)))
	say(2, "same-process same-handle held=exclusive try=exclusive,nowait again -> %s", errText(lock(mine, exclusive|noWait)))
	_ = unlock(mine)
	_ = unlock(mine)
	must(0, lock(mine, shared|noWait))
	say(2, "same-process same-handle held=shared try=exclusive,nowait (upgrade) -> %s", errText(lock(mine, exclusive|noWait)))
	_ = unlock(mine)
	_ = unlock(mine)
	must(0, lock(mine, exclusive|noWait))
	say(2, "close-of-the-handle: other handle try=exclusive,nowait before -> %s", errText(lock(other, exclusive|noWait)))
	_ = mine.Close()
	say(2, "close-of-the-handle: other handle try=exclusive,nowait after -> %s", errText(lock(other, exclusive|noWait)))
	_ = unlock(other)
	mine = other

	withChild := startHolder(path, "ex,spawn")
	waitFor("the child of the holder", 10*time.Second, func() bool { return exists(withChild.ready + ".child") })
	say(2, "held=exclusive-by-another-that-started-a-child holder-killed, child alive -> %s", freedAfterKill(mine, withChild))
	killListed(withChild.ready + ".child")

	inherited := startHolder(path, "ex,spawn,inherit")
	waitFor("the child of the holder", 10*time.Second, func() bool { return exists(inherited.ready + ".child") })
	say(2, "held=exclusive-by-another-whose-child-inherited-the-handle holder-killed, child alive -> %s", freedAfterKill(mine, inherited))
	killListed(inherited.ready + ".child")
	say(2, "after the child that inherited the handle is killed too: try=exclusive,nowait -> %s", func() string {
		freed := waitFor("the lock", 3*time.Second, func() bool { return lock(mine, exclusive|noWait) == nil })
		_ = unlock(mine)
		return fmt.Sprint("freed=", freed)
	}())
	passed := exec.Command(self(), "hang", filepath.Join(folder, "extra"))
	passed.ExtraFiles = []*os.File{mine}
	say(2, "exec.Cmd with ExtraFiles, as xp gives the lock to pre-commit: Start -> %s", errText(passed.Start()))
	if passed.Process != nil {
		_ = passed.Process.Kill()
		_ = passed.Wait()
	}

	directory := must(os.Open(folder))
	say(2, "handle=folder-opened-by-os.Open try=exclusive,nowait -> %s", errText(lock(directory, exclusive|noWait)))
	say(2, "handle=folder-opened-by-os.Open try=shared,nowait -> %s", errText(lock(directory, shared|noWait)))
	_ = directory.Close()

	content := filepath.Join(folder, "with-content")
	must(0, os.WriteFile(content, []byte("hello"), 0o600))
	atStart := startHolder(content, "ex")
	_, err := os.ReadFile(content)
	say(2, "mandatory: another holds exclusive on byte 0 of a file with content; os.ReadFile -> %s", errText(err))
	say(2, "mandatory: same; os.WriteFile -> %s", errText(os.WriteFile(content, []byte("other"), 0o600)))
	say(2, "mandatory: same; os.Remove -> %s", errText(os.Remove(content)))
	say(2, "mandatory: same; os.Rename away -> %s", errText(os.Rename(content, content+".moved")))
	atStart.kill()
	must(0, os.WriteFile(content, []byte("hello"), 0o600))
	farAway := startHolder(content, "ex,far")
	_, err = os.ReadFile(content)
	say(2, "mandatory: another holds exclusive on a byte far past the end; os.ReadFile -> %s", errText(err))
	say(2, "mandatory: same; os.WriteFile -> %s", errText(os.WriteFile(content, []byte("other"), 0o600)))
	farAway.kill()
	empty := startHolder(path, "ex")
	_, err = os.ReadFile(path)
	say(2, "mandatory: another holds exclusive on byte 0 of an empty file; os.ReadFile -> %s", errText(err))
	empty.kill()
}

func killListed(pidFile string) {
	for _, line := range strings.Fields(string(must(os.ReadFile(pidFile)))) {
		var pid int
		if _, err := fmt.Sscan(line, &pid); err == nil {
			if process, err := os.FindProcess(pid); err == nil {
				_ = process.Kill()
			}
		}
	}
}
