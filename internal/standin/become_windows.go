package standin

import "os"

// become runs the program in the place of the stand-in and ends as it ends: Windows has no way to leave a process to
// another program.
func become(program string, args []string) int {
	return runInItsPlace(program, args, &streams{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr})
}
