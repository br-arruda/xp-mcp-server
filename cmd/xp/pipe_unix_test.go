//go:build unix

package main_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// heldSource answers a path to read from and how the test opens it to write: who reads it is held back until the test
// opens it, and the open waits for the reader, as a named pipe does.
func heldSource(t *testing.T) (path string, open func() io.WriteCloser) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "source")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, func() io.WriteCloser {
		writer, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		return writer
	}
}

// interruptTheCaller is a play that stops who called the stand-in as Ctrl-C does, and fails.
func interruptTheCaller(*testing.T) standin.Play {
	return func(call *standin.Call) standin.Then {
		_ = syscall.Kill(call.Parent, syscall.SIGINT)
		return standin.Exit(1)
	}
}

// runToAFullOutput runs the built xp with its error output, and its output too when both, where every write fails.
// Only Linux has a device that is full; a file that is open only to be read refuses each write on every system.
func runToAFullOutput(t *testing.T, checkout string, both bool, args ...string) {
	t.Helper()
	readOnly, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = readOnly.Close() }()
	command := exec.Command(binary, args...)
	command.Dir, command.Stderr = checkout, readOnly
	if both {
		command.Stdout = readOnly
	}
	if err := command.Run(); command.ProcessState == nil {
		t.Fatal(err)
	}
}
