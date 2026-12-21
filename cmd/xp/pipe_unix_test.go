//go:build unix

package main_test

import (
	"syscall"
	"testing"
)

// makeNamedPipe makes what holds back who opens it until the test opens the other end.
func makeNamedPipe(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}
