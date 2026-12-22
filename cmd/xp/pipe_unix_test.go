//go:build unix

package main_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
func runToAFullOutput(t *testing.T, checkout string, both bool, args ...string) {
	t.Helper()
	redirected := " 2>/dev/full"
	if both {
		redirected = " >/dev/full 2>&1"
	}
	command := exec.Command("sh", "-c", binary+" "+strings.Join(args, " ")+redirected)
	command.Dir = checkout
	_ = command.Run()
}
