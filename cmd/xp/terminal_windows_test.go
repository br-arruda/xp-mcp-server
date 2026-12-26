package main_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/charmbracelet/x/conpty"
	"golang.org/x/sys/windows"
)

// endOfInput is what a person types at a console to say that there is no more: Ctrl+Z at the start of a line, and Enter.
const endOfInput = "\x1a\r"

// pseudoTerminal is the side of who sits at a pseudo-console, with a program at the other.
type pseudoTerminal struct {
	console *conpty.ConPty
	// The ends of its pipes that are of who sits at it.
	keys, screen *os.File
	program      windows.Handle
	hungUp       sync.Once
	// When the console last sent something, in nanoseconds.
	lastSent atomic.Int64
}

// openPseudoTerminal starts the command with a new pseudo-console of the size as its console.
func openPseudoTerminal(cmd *exec.Cmd, columns, rows int, outputOnly bool) (*pseudoTerminal, error) {
	keysRead, keysWrite, screenRead, screenWrite, err := conpty.CreatePipes()
	if err != nil {
		return nil, err
	}
	p := &pseudoTerminal{keys: os.NewFile(keysWrite, "keys"), screen: os.NewFile(screenRead, "screen")}
	p.console, err = conpty.NewWithPipes(keysRead, keysWrite, screenRead, screenWrite, columns, rows, 0)
	// The console has its own copies of these two, and what it sends ends only when no other is open.
	err = errors.Join(err, windows.CloseHandle(windows.Handle(keysRead)), windows.CloseHandle(windows.Handle(screenWrite)))
	if err != nil {
		if p.console != nil {
			windows.ClosePseudoConsole(windows.Handle(p.console.Fd()))
		}
		return nil, errors.Join(err, p.keys.Close(), p.screen.Close())
	}
	path, attr := cmd.Path, &syscall.ProcAttr{Dir: cmd.Dir, Env: cmd.Env}
	if outputOnly {
		// Only a shell leaves a program the console and gives it another input. The quotes around the whole line are
		// the ones that /s takes away.
		path = os.Getenv("ComSpec")
		attr.Sys = &syscall.SysProcAttr{CmdLine: `cmd /d /s /c "` + windows.ComposeCommandLine(cmd.Args) + ` < NUL"`}
	}
	_, program, err := p.console.Spawn(path, cmd.Args, attr)
	if err != nil {
		windows.ClosePseudoConsole(windows.Handle(p.console.Fd()))
		return nil, errors.Join(err, p.keys.Close(), p.screen.Close())
	}
	p.program = windows.Handle(program)
	return p, nil
}

func (p *pseudoTerminal) Read(sent []byte) (int, error) {
	n, err := p.console.Read(sent)
	p.lastSent.Store(time.Now().UnixNano())
	return n, err
}

// Write goes through the file of the pipe, which refuses a write after it was closed: the handle alone could by then
// be of another file.
func (p *pseudoTerminal) Write(keys []byte) (int, error) { return p.keys.Write(keys) }

func (p *pseudoTerminal) wait() (status int, err error) {
	if event, err := windows.WaitForSingleObject(p.program, windows.INFINITE); err != nil || event != windows.WAIT_OBJECT_0 {
		return 0, fmt.Errorf("waiting for the program at the console: event %#x, %w", event, err)
	}
	var code uint32
	err = windows.GetExitCodeProcess(p.program, &code)
	return int(code), err
}

func (p *pseudoTerminal) kill() { _ = windows.TerminateProcess(p.program, 1) }

// hangUp closes the console, which then sends what it still has to paint and ends what it sends. Before Windows 11
// 24H2 the call returns only when all of it was read, so it is made while the test reads. The console paints a
// moment after the program wrote, so it is given that moment, and closed only when it has been quiet for a while, at
// most a second later.
func (p *pseudoTerminal) hangUp() {
	p.hungUp.Do(func() {
		time.Sleep(50 * time.Millisecond)
		for since := time.Now(); time.Since(since) < time.Second && time.Since(time.Unix(0, p.lastSent.Load())) < 100*time.Millisecond; {
			time.Sleep(10 * time.Millisecond)
		}
		windows.ClosePseudoConsole(windows.Handle(p.console.Fd()))
	})
}

// close is not the one of the library, which closes the console and at once the pipe that the console still writes
// to, and would close the console a second time. A read that never ended, because a program that was left behind
// holds the console, and a write that nothing takes are given up first: a pipe is not closed while it is used.
func (p *pseudoTerminal) close() {
	p.hangUp()
	_ = windows.CancelIoEx(windows.Handle(p.console.OutPipeReadFd()), nil)
	_ = windows.CancelIoEx(windows.Handle(p.console.InPipeWriteFd()), nil)
	_ = errors.Join(p.keys.Close(), p.screen.Close(), windows.CloseHandle(p.program))
}
