package core_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// forgets makes this binary a process of tests whose test asks for no home.
const forgets = "CORE_TEST_FORGETS_ITS_HOME"

func TestATestThatForgetsToAskForAHomeWritesInOneMadeUpForItsPackageAndSendsNothing(t *testing.T) {
	if os.Getenv(forgets) != "" {
		if err := core.ConfirmPrograms(map[string]string{"git": gittest.RealGit(t)}); err != nil {
			t.Fatal(err)
		}
		createProject(t, openWorkspace(t, gittest.NewCheckout(t, origin)), "sample")
		return
	}
	// It stands for the home of the person, which no test may use, not even this one.
	home, remote := t.TempDir(), filepath.Join(t.TempDir(), "remote.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	gittest.WriteFile(t, filepath.Join(home, ".config", "xp", "config.toml"), "[organizations.acme]\nremote = '"+remote+"'\n"+gittest.Programs(t))
	before := filesIn(t, home)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	forgetful := exec.Command(program, "-test.v", "-test.run", "^"+t.Name()+"$")
	forgetful.Env = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return strings.HasPrefix(name, "XDG_") || strings.HasPrefix(name, "GIT_") || name == "HOME" || name == standin.MadeUp
	}), forgets+"=1", "HOME="+home, "USERPROFILE="+home)

	said, err := forgetful.CombinedOutput()

	if err != nil || !strings.Contains(string(said), "--- PASS: "+t.Name()) {
		t.Fatalf("the test that forgets its home did not write a project: %v\n%s", err, said)
	}
	if after := filesIn(t, home); !slices.Equal(after, before) {
		t.Errorf("the home of the person has %q, want it as it was: %q", after, before)
	}
	if sent := gittest.Git(t, remote, "for-each-ref"); sent != "" {
		t.Errorf("the remote of the person received %q, want nothing", sent)
	}
}

func filesIn(t *testing.T, folder string) []string {
	t.Helper()
	var files []string
	if err := filepath.WalkDir(folder, func(path string, _ os.DirEntry, err error) error {
		files = append(files, path)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}
