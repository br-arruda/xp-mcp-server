package main_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// heldSource answers a path to read from and how the test opens it to write: who reads it is held back until the test
// opens it, and the open waits for the reader. Windows keeps its named pipes apart from the files, under a name of
// their own, and the reader reaches the one the test made.
func heldSource(t *testing.T) (path string, open func() io.WriteCloser) {
	t.Helper()
	path = fmt.Sprintf(`\\.\pipe\xp-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	pipe, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_OUTBOUND, windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	writer := os.NewFile(uintptr(pipe), path)
	t.Cleanup(func() { _ = writer.Close() })
	return path, func() io.WriteCloser {
		// The reader may have come before the test waited for it.
		if err := windows.ConnectNamedPipe(pipe, nil); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
			t.Fatal(err)
		}
		return readBeforeClosed{writer}
	}
}

// readBeforeClosed closes its pipe only once the reader has read all that was written: Windows promises the reader
// what is in a pipe only while the end that made it is open.
type readBeforeClosed struct{ *os.File }

func (pipe readBeforeClosed) Close() error {
	return errors.Join(windows.FlushFileBuffers(windows.Handle(pipe.Fd())), pipe.File.Close())
}

// interruptTheCaller is a play that stops who called the stand-in as Ctrl-C does, and fails. xp takes no Ctrl-C of its
// console, so Windows ends it at once, as a kill does, and with it the job that holds its git.
func interruptTheCaller(*testing.T) standin.Play { return standin.KillTheCaller }

// runToAFullOutput runs the built xp with its error output, and its output too when both, where every write fails.
// Windows has no device that refuses a write; a pipe whose reader is gone refuses each.
func runToAFullOutput(t *testing.T, checkout string, both bool, args ...string) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = write.Close() }()
	command := exec.Command(binary, args...)
	command.Dir, command.Stderr = checkout, write
	if both {
		command.Stdout = write
	}
	_ = command.Run()
}
