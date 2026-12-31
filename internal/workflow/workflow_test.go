package workflow_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"
)

type workflow struct {
	On          map[string]any
	Permissions map[string]string
	Env         map[string]string
	Jobs        map[string]struct {
		Name, If    string
		Needs       any
		Outputs     map[string]string
		Permissions map[string]string
		Strategy    struct{ Matrix map[string]any }
		Steps       []struct {
			ID, Name, If    string
			Run, Uses       string
			Env             map[string]string
			With            map[string]any
			ContinueOnError bool `yaml:"continue-on-error"`
			Limit           int  `yaml:"timeout-minutes"`
		}
	}
}

func namesOf(needs any) []string {
	switch needs := needs.(type) {
	case string:
		return []string{needs}
	case []any:
		var names []string
		for _, name := range needs {
			names = append(names, name.(string))
		}
		return names
	}
	return nil
}

func read(t *testing.T, name string) workflow {
	t.Helper()
	content, err := os.ReadFile("../../.github/workflows/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var read workflow
	if err := yaml.Unmarshal(content, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

func runStep(t *testing.T, folder, job, name string, env ...string) (string, error) {
	t.Helper()
	workflow := read(t, "ci.yml")
	return runScript(t, folder, script(t, workflow, job, name), append(env, "PROCESSES="+workflow.Env["PROCESSES"])...)
}

func script(t *testing.T, workflow workflow, job, name string) string {
	t.Helper()
	for _, step := range workflow.Jobs[job].Steps {
		if step.Name == name {
			return step.Run
		}
	}
	t.Fatalf("the job %s has no step %q", job, name)
	return ""
}

func runScript(t *testing.T, folder, script string, env ...string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		// The runner of GitHub writes a script with the line ends of its system.
		script = strings.ReplaceAll(script, "\n", "\r\n")
	}
	file := filepath.Join(t.TempDir(), "script")
	write(t, file, script)
	command := exec.Command("nu", file)
	command.Dir = folder
	command.Env = append(os.Environ(), env...)
	said, err := command.CombinedOutput()
	return string(said), err
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func contains(t *testing.T, said string, wanted ...string) {
	t.Helper()
	for _, text := range wanted {
		if !strings.Contains(said, text) {
			t.Errorf("it does not say %q:\n%s", text, said)
		}
	}
}

func TestTheWorkflowInstallsTheNushellOfMise(t *testing.T) {
	content, err := os.ReadFile("../../mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	var mise struct{ Tools map[string]string }
	if err := toml.Unmarshal(content, &mise); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, "ci.yml").Env["NUSHELL"], mise.Tools["nu"]; got != want || want == "" {
		t.Errorf("NUSHELL is %q in .github/workflows/ci.yml, and nu is %q in mise.toml", got, want)
	}
}

func TestAPartFailsWithItsTestsAndSaysWhichFailedAndWhichWereSkipped(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "go.mod"), "module example.com/sample\n\ngo 1.27\n")
	write(t, filepath.Join(folder, "ends", "ends_test.go"), `package ends

import "testing"

func TestPasses(t *testing.T) { t.Log("nothing to see") }
func TestFails(t *testing.T)  { t.Error("two is not three") }
func TestSkips(t *testing.T)  { t.Log("a line before"); t.Skip("no terminal here") }

func TestHolderProcess(t *testing.T) { t.Skip("started by no test") }
`)
	write(t, filepath.Join(folder, "hangs", "hangs_test.go"), `package hangs

import (
	"testing"
	"time"
)

func TestHangs(t *testing.T) { t.Log("waiting"); time.Sleep(time.Hour) }
`)

	said, err := runStep(t, folder, "windows-parts", "The tests", "TESTS=-run ^Test -timeout 3s ./...")
	if err == nil {
		t.Errorf("the step passed with tests that failed:\n%s", said)
	}
	contains(t, said, "FAIL\texample.com/sample/ends", "FAIL\texample.com/sample/hangs")

	said, err = runStep(t, folder, "windows-parts", "What failed and what was skipped")
	if err != nil {
		t.Errorf("%v:\n%s", err, said)
	}
	contains(t, said,
		"::group::example.com/sample/ends TestFails failed", "two is not three",
		"::group::example.com/sample/hangs TestHangs never ended", "waiting",
		"1 tests skipped.")
	if strings.Contains(said, "nothing to see") {
		t.Errorf("it says a test that passed:\n%s", said)
	}
	skipped, err := os.ReadFile(filepath.Join(folder, "skipped.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(skipped), "example.com/sample/ends TestSkips\tends_test.go:7: no terminal here\n"; got != want {
		t.Errorf("the list of the skipped tests is %q, want %q", got, want)
	}
}

func TestASystemThatDoesNotSkipTheTestsOfLinuxFails(t *testing.T) {
	const both, here, onLinux = "sample TestBoth", "sample TestHere", "sample TestOnLinux"
	for name, test := range map[string]struct {
		linux string
		parts []string
		fails bool
		says  string
	}{
		"the same tests":         {both + "\n", []string{both + "\twhy\n", both + "\twhy\n"}, false, "Windows skipped 1 tests, and Linux 1."},
		"none":                   {"", []string{""}, false, "Windows skipped 0 tests, and Linux 0."},
		"one only on the system": {both + "\n", []string{both + "\twhy\n", here + "\tno terminal\n"}, true, "::error::" + here + " was skipped on Windows and not on Linux: no terminal"},
		"one only on Linux":      {both + "\n" + onLinux + "\n", []string{both + "\twhy\n"}, true, "::error::" + onLinux + " was skipped on Linux and not on Windows"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			write(t, filepath.Join(folder, "linux", "skipped.txt"), test.linux)
			for i, part := range test.parts {
				write(t, filepath.Join(folder, "parts", string(rune('a'+i)), "skipped.txt"), part)
			}
			said, err := runStep(t, folder, "windows", "The system skipped the tests that Linux skipped, and no other", "SYSTEM=Windows")
			if (err != nil) != test.fails {
				t.Errorf("the step ended with %v", err)
			}
			contains(t, said, test.says)
		})
	}
}
