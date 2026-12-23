//go:build !windows

package program

import "os/exec"

// inPath answers the file that the PATH finds for the program. One of a relative entry comes with a refusal, and is
// known by its path.
func inPath(name string) string {
	found, _ := exec.LookPath(name)
	return found
}
