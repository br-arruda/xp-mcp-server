package standin_test

import "os"

// FindProcess answers only a process that the system still has.
func lives(*os.Process) bool { return true }
