package main_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binary string

func TestMain(m *testing.M) {
	os.Exit(runWithBuiltBinary(m))
}

func runWithBuiltBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "xp-binary")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	binary = filepath.Join(dir, "xp")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building xp: %v\n%s", err, output)
		return 1
	}
	return m.Run()
}

func TestWithoutASubcommandOrWithAnUnknownOneTheUsageIsPrintedAndTheExitStatusIsNotZero(t *testing.T) {
	for _, args := range [][]string{{}, {"serve"}, {"mcp", "extra"}} {
		var stderr strings.Builder
		cmd := exec.Command(binary, args...)
		cmd.Stderr = &stderr

		err := cmd.Run()

		var exitError *exec.ExitError
		if !errors.As(err, &exitError) || exitError.ExitCode() == 0 {
			t.Errorf("xp %v: error = %v, want a non-zero exit status", args, err)
		}
		if !strings.Contains(stderr.String(), "usage: xp mcp") {
			t.Errorf("xp %v printed %q, want the usage", args, stderr.String())
		}
	}
}
