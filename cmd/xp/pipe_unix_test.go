//go:build unix

package main_test

import (
	"syscall"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// makeNamedPipe makes what holds back who opens it until the test opens the other end.
func makeNamedPipe(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

// interruptTheCaller is a play that stops who called the stand-in as Ctrl-C does, and fails.
func interruptTheCaller(*testing.T) standin.Play {
	return func(call *standin.Call) standin.Then {
		_ = syscall.Kill(call.Parent, syscall.SIGINT)
		return standin.Exit(1)
	}
}
