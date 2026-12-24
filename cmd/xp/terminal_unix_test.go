//go:build unix

package main_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// endOfInput is what a person types at the start of a line to say that there is no more.
const endOfInput = "\x04"

// pseudoTerminal is the side of who sits at a pseudo-terminal, with a program at the other.
type pseudoTerminal struct {
	// A terminal of BSD throws away what was not read of it yet when the last program at it closes it, so the test
	// holds the side of the program open until it has read all.
	ofThePerson, ofTheProgram *os.File
	cmd                       *exec.Cmd
	ended                     atomic.Bool
}

// openPseudoTerminal starts the command in a session of its own, whose terminal is a new one of the size.
func openPseudoTerminal(cmd *exec.Cmd, columns, rows int, outputOnly bool) (*pseudoTerminal, error) {
	ofThePerson, ofTheProgram, err := pty.Open()
	if err != nil {
		return nil, err
	}
	terminal := &pseudoTerminal{ofThePerson: ofThePerson, ofTheProgram: ofTheProgram, cmd: cmd}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = ofTheProgram, ofTheProgram, ofTheProgram
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if outputOnly {
		null, err := os.Open(os.DevNull)
		if err != nil {
			terminal.close()
			return nil, err
		}
		defer func() { _ = null.Close() }()
		// The session takes its terminal from the output, because the input is none.
		cmd.Stdin, cmd.SysProcAttr.Ctty = null, 1
	}
	err = pty.Setsize(ofThePerson, &pty.Winsize{Cols: uint16(columns), Rows: uint16(rows)})
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		terminal.close()
		return nil, err
	}
	return terminal, nil
}

// Read ends when the program ended and nothing more is there to read: a program that it left behind may hold the
// terminal for long. It waits with select, because the poll of macOS takes no device.
func (p *pseudoTerminal) Read(sent []byte) (int, error) {
	terminal := int(p.ofThePerson.Fd())
	for {
		// What the program wrote last is in the terminal when it ended, so the end is asked about before the wait.
		ended := p.ended.Load()
		var waiting unix.FdSet
		waiting.Set(terminal)
		wait := unix.NsecToTimeval(int64(20 * time.Millisecond))
		ready, err := unix.Select(terminal+1, &waiting, nil, nil, &wait)
		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return 0, err
		case ready > 0:
			return p.ofThePerson.Read(sent)
		case ended:
			return 0, io.EOF
		}
	}
}

func (p *pseudoTerminal) Write(keys []byte) (int, error) { return p.ofThePerson.Write(keys) }

func (p *pseudoTerminal) wait() (status int, err error) {
	err = p.cmd.Wait()
	p.ended.Store(true)
	if _, failed := errors.AsType[*exec.ExitError](err); failed {
		err = nil
	}
	return p.cmd.ProcessState.ExitCode(), err
}

func (p *pseudoTerminal) kill() { _ = p.cmd.Process.Kill() }

// hangUp has nothing to do here: what the terminal sends ends by itself after the program.
func (p *pseudoTerminal) hangUp() {}

func (p *pseudoTerminal) close() { _ = errors.Join(p.ofThePerson.Close(), p.ofTheProgram.Close()) }
