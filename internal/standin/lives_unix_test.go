//go:build unix

package standin_test

import (
	"os"
	"syscall"
)

func lives(process *os.Process) bool { return process.Signal(syscall.Signal(0)) == nil }
