package main_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestABinaryBuiltWithTheLinkerFlagsGoReleaserSetsSaysThatRelease(t *testing.T) {
	released := filepath.Join(t.TempDir(), "xp")
	flags := "-X main.version=0.3.0 -X main.commit=1a2b3c4 -X main.date=2026-12-15T17:04:44Z"
	if output, err := exec.Command("go", "build", "-ldflags", flags, "-o", released, ".").CombinedOutput(); err != nil {
		t.Fatalf("building xp with %s: %v\n%s", flags, err, output)
	}

	output, err := exec.Command(released, "--version").Output()

	if want := "xp 0.3.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z)\n"; err != nil || string(output) != want {
		t.Errorf("xp --version: error = %v, printed %q; want %q", err, output, want)
	}
}
