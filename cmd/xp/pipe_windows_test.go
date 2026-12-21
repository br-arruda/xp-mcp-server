package main_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func makeNamedPipe(t *testing.T, _ string) {
	t.Helper()
	t.Skip("Windows has no named pipe among its files, which this test holds a command back with; story 162 brings to Windows the tests that do")
}

func interruptTheCaller(t *testing.T) standin.Play {
	t.Helper()
	t.Skip("a test stops a command as Ctrl-C does, by a signal, only on Linux and macOS; story 162 brings it to Windows")
	return nil
}
