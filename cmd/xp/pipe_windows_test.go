package main_test

import "testing"

func makeNamedPipe(t *testing.T, _ string) {
	t.Helper()
	t.Skip("Windows has no named pipe among its files, which this test holds a command back with; stories 153 and 162 bring to Windows the tests that do")
}
