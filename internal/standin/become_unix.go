//go:build unix

package standin

import (
	"fmt"
	"os"
	"syscall"
)

// become leaves the process to the program, which keeps its number, its parent and all that it was handed.
func become(program string, args []string) int {
	err := syscall.Exec(program, append([]string{program}, args...), os.Environ())
	fmt.Fprintln(os.Stderr, "stand-in:", err)
	return notTold
}

// endWhatStillRuns does nothing: a file that a process still runs is removed as any other.
func endWhatStillRuns(string) {}
