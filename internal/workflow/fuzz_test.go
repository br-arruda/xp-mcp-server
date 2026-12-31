package workflow_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestEveryFuzzTargetRunsAndOneThatBreaksSaysTheInputToKeep(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "go.mod"), "module example.com/sample\n\ngo 1.27\n")
	// Written as they are, the script would take them for targets of this package.
	const begins = "\n\nimport \"testing\"\n\nfunc "
	write(t, filepath.Join(folder, "sound", "sound_test.go"), "package sound"+begins+"FuzzSound(f *testing.F) { f.Fuzz(func(*testing.T, string) {}) }\n")
	write(t, filepath.Join(folder, "broken", "broken_test.go"), "package broken"+begins+`FuzzBroken(f *testing.F) {
	f.Add("sound")
	f.Fuzz(func(t *testing.T, given string) {
		if given != "sound" {
			t.Error("it breaks")
		}
	})
}
`)
	script, err := filepath.Abs("../../scripts/fuzz.nu")
	if err != nil {
		t.Fatal(err)
	}
	// Go answers a test from its cache unless a file that the test itself looked at changed, and only nu opens this one.
	if _, err := os.Stat(script); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("nu", script, "--inputs", "2000")
	command.Dir = folder
	output, err := command.CombinedOutput()
	said := strings.ReplaceAll(string(output), "\r\n", "\n")

	if err == nil {
		t.Error("it passed with a target that failed")
	}
	kept, _ := filepath.Glob(filepath.Join(folder, "broken", "testdata", "fuzz", "FuzzBroken", "*"))
	if len(kept) != 1 {
		t.Fatalf("the inputs kept are %q, want one:\n%s", kept, said)
	}
	input, err := os.ReadFile(kept[0])
	if err != nil {
		t.Fatal(err)
	}
	file, err := filepath.Rel(folder, kept[0])
	if err != nil {
		t.Fatal(err)
	}
	contains(t, said, "now fuzzing", "ok  \texample.com/sample/sound", " as "+file+":\n"+string(input), "These targets failed: FuzzBroken\n")
}

func TestThePartsOfEachSystemRunTheInputsThatAreKeptOfEveryPackage(t *testing.T) {
	content, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					Include []struct{ Packages, Run string }
				}
			}
		}
	}
	if err := yaml.Unmarshal(content, &workflow); err != nil {
		t.Fatal(err)
	}
	for _, job := range []string{"windows-parts", "macos-parts"} {
		runs := map[string]bool{}
		for _, part := range workflow.Jobs[job].Strategy.Matrix.Include {
			runs[part.Packages] = runs[part.Packages] || regexp.MustCompile(part.Run).MatchString("FuzzAnyTarget")
		}
		if len(runs) == 0 {
			t.Errorf("the job %s has no part", job)
		}
		for packages, isRun := range runs {
			if !isRun {
				t.Errorf("no part of the job %s runs the fuzz targets of %q", job, packages)
			}
		}
	}
}

func TestTheInputsThatGoMakesAreTriedInTheWholeCIOfAPullRequestAndHoldNoRelease(t *testing.T) {
	jobs := read(t, "ci.yml").Jobs
	if got, want := jobs["fuzz"].If, "github.event_name == 'pull_request' && "+wholeCI; got != want {
		t.Errorf("fuzz runs when %q, want %q", got, want)
	}
	// Without it the condition has nothing to read, and is never true.
	if got := fmt.Sprint(jobs["fuzz"].Needs); got != "[full]" {
		t.Errorf("fuzz waits for %s, want [full]", got)
	}
	// GitHub skips a job when one that it waits for, also through another, was skipped.
	waits := []string{"release"}
	for n := 0; n < len(waits); n++ {
		switch needs := jobs[waits[n]].Needs.(type) {
		case string:
			waits = append(waits, needs)
		case []any:
			for _, name := range needs {
				waits = append(waits, name.(string))
			}
		}
	}
	if !slices.Contains(waits, "build") || slices.Contains(waits, "fuzz") {
		t.Errorf("the release waits for %v, want build and not fuzz among them", waits)
	}
}
