package standin_test

import "os"

// FindProcess answers only a process that the system still has.
func lives(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = process.Release()
	return true
}
