//go:build unix

package workflow_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAFileThatRunsStillRunsAfterThePassageOrTheCheckNamesIt(t *testing.T) {
	const program = "acme/projects/shop/spikes/K003/probe/main.go"
	before := recordsWith(t, recordsOfModel5, nil)
	if err := os.Chmod(filepath.Join(before, "acme/shop/shop/it02/K003/probe/main.go"), 0o700); err != nil {
		t.Fatal(err)
	}
	after := filepath.Join(t.TempDir(), "after")
	if said, err := nu(t, "passage.nu", before, after); err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}
	if said, err := nu(t, "check-passage.nu", before, after); err != nil {
		t.Fatalf("the check fails: %v:\n%s", err, said)
	}

	if err := os.Chmod(filepath.Join(after, program), 0o600); err != nil {
		t.Fatal(err)
	}
	said, err := nu(t, "check-passage.nu", before, after)
	if err == nil {
		t.Error("the check passed")
	}
	contains(t, said, program+": ")
}
