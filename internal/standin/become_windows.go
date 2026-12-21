package standin

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// become runs the program in the place of the stand-in and ends as it ends: Windows has no way to leave a process to
// another program.
func become(program string, args []string) int {
	cmd := exec.Command(program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	if _, ended := errors.AsType[*exec.ExitError](err); err != nil && !ended {
		fmt.Fprintln(os.Stderr, "stand-in:", err)
		return notTold
	}
	return cmd.ProcessState.ExitCode()
}
