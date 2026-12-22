//go:build unix

package standin_test

import (
	"os"
	"syscall"
)

func lives(pid int) bool {
	process, err := os.FindProcess(pid)
	return err == nil && process.Signal(syscall.Signal(0)) == nil
}
