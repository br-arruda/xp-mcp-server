package main_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// onANewHostWith answers a checkout, the folder where the records will be, and the file where the false pre-commit
// writes how it was called.
func onANewHostWith(t *testing.T, preCommit string) (checkout, root, calls string) {
	t.Helper()
	home := gittest.IsolateOnANewHost(t)
	folder := t.TempDir()
	calls = filepath.Join(folder, "calls")
	// Only these are found, so that the pre-commit of who runs the tests is never called.
	for _, name := range []string{"git", "sh", "mkdir", "script"} {
		if path, err := exec.LookPath(name); err == nil {
			if err := os.Symlink(path, filepath.Join(folder, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if preCommit != "" {
		script := "#!/bin/sh\necho \"$PWD $*\" >> " + calls + "\n" + preCommit + "\n[ \"$1\" != install ] || { mkdir -p .git/hooks && : > .git/hooks/pre-commit; }\n"
		mustWrite(t, filepath.Join(folder, "pre-commit"), script)
		if err := os.Chmod(filepath.Join(folder, "pre-commit"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", folder)
	checkout = gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "edit", "settings", "--program", "git="+filepath.Join(folder, "git"))
	return checkout, filepath.Join(home, ".local/share/xp"), calls
}

func preCommitOf(t *testing.T) string { return pathOf(t, "pre-commit") }

func checkCalls(t *testing.T, calls string, want ...string) {
	t.Helper()
	content, err := os.ReadFile(calls)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if got := strings.TrimSuffix(string(content), "\n"); got != strings.Join(want, "\n") {
		t.Errorf("pre-commit was called with\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

func checkHooksAnswer(t *testing.T, root, answer string) {
	t.Helper()
	if line := "\"" + root + "\" = " + answer + "\n"; (answer != "") != strings.Contains(configOf(t), "[hooks]\n"+line) || answer == "" && strings.Contains(configOf(t), "[hooks]") {
		t.Errorf("the configuration is %q, want the answer %q", configOf(t), answer)
	}
}

func TestSetupPreparesTheRepositoryAsksAboutTheHooksAndTheSecondTimeSaysThatAllIsInPlace(t *testing.T) {
	checkout, root, calls := onANewHostWith(t, "true")

	seen, status := atATerminal(t, checkout, "y\n\n", "setup")

	checkSeen(t, seen, status, 0, root, "gitleaks, pre-commit-hooks and markdownlint-cli2", "a second longer", "[y/N]", "pre-commit ["+preCommitOf(t)+"]: ",
		"Created the repository of the records in "+root+"\n", "Wrote .gitignore\n", "Wrote .pre-commit-config.yaml\n", "Wrote .markdownlint.yaml\n", "Installed the hooks on this machine\n")
	checkCalls(t, calls, root+" install-hooks", root+" install")
	checkHooksAnswer(t, root, "true")
	if !strings.Contains(configOf(t), "pre-commit = \""+preCommitOf(t)+"\"\n") {
		t.Errorf("the configuration is %q, want pre-commit confirmed", configOf(t))
	}
	if strings.Contains(seen, "run xp setup") {
		t.Errorf("what was seen is\n%s\nwant no advice to run what was run", seen)
	}

	seen, status = atATerminal(t, checkout, "", "setup")

	want := "Already there: the repository of the records in " + root + "\nAlready there: .gitignore\nAlready there: .pre-commit-config.yaml\n" +
		"Already there: .markdownlint.yaml\nAlready there: the hooks on this machine\nAll is in place.\n"
	if seen != want || status != 0 {
		t.Errorf("the second time printed %q with exit status %d, want %q", seen, status, want)
	}
	// The configuration may have changed since, and need another version of a hook.
	checkCalls(t, calls, root+" install-hooks", root+" install", root+" install-hooks")
}

func TestANoToTheHooksIsKeptAndAskedAgainOnlyBySetup(t *testing.T) {
	checkout, root, calls := onANewHostWith(t, "true")

	seen, status := atATerminal(t, checkout, "what\n\n", "setup")

	checkSeen(t, seen, status, 0, "answer y or n", "Declined the hooks on this machine\n")
	checkHooksAnswer(t, root, "false")
	checkCalls(t, calls)
	if _, stderr, _ := runXP(t, checkout, "create", "project", "feature-a"); strings.Contains(stderr, "setup") {
		t.Errorf("after the answer the next command says %q", stderr)
	}
	seen, _ = atATerminal(t, checkout, "y\n\n", "setup")
	checkSeen(t, seen, 0, 0, "[y/N]", "Installed the hooks")
	checkHooksAnswer(t, root, "true")

	declined := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, declined, 0, 0, "Declined the hooks on this machine\n", "pre-commit uninstall")
	checkHooksAnswer(t, root, "false")
}

func TestWithoutATerminalSetupInstallsNothingUntilTheFlagAndTheProgramAreGiven(t *testing.T) {
	checkout, root, calls := onANewHostWith(t, "true")

	printed := mustRun(t, checkout, "setup")

	confirm := "xp edit settings --program pre-commit=" + preCommitOf(t)
	checkSeen(t, printed, 0, 0, "Wrote .pre-commit-config.yaml\n", "gitleaks", "a second longer", "only with the yes of the person", confirm+" && xp setup --accept-hooks\n")
	checkHooksAnswer(t, root, "")
	_, stderr, status := runXP(t, checkout, "setup", "--accept-hooks")
	checkSeen(t, stderr, status, 1, "pre-commit was not confirmed", confirm)
	checkCalls(t, calls)
	mustRun(t, checkout, strings.Fields(confirm)[1:]...)

	printed = mustRun(t, checkout, "setup", "--accept-hooks", "--output", "json")

	var record struct {
		Folder  string
		Done    []string
		InPlace []string `json:"in_place"`
	}
	if err := json.Unmarshal([]byte(printed), &record); err != nil || record.Folder != root || len(record.Done) != 1 || len(record.InPlace) != 4 {
		t.Errorf("xp setup --output json printed %s (%v)", printed, err)
	}
	checkCalls(t, calls, root+" install-hooks", root+" install")
	checkHooksAnswer(t, root, "true")
	_, stderr, status = runXP(t, checkout, "setup", "--accept-hooks", "--decline-hooks")
	checkSeen(t, stderr, status, 2, "only one")
}

func TestWithoutPreCommitSetupSaysHowToInstallItAndDoesTheRest(t *testing.T) {
	checkout, root, _ := onANewHostWith(t, "")

	seen, status := atATerminal(t, checkout, "", "setup")

	checkSeen(t, seen, status, 0, "Wrote .markdownlint.yaml\n", "here is no pre-commit on this machine", "https://pre-commit.com/#install", "xp setup")
	checkHooksAnswer(t, root, "")
	_, stderr, status := runXP(t, checkout, "setup", "--accept-hooks")
	checkSeen(t, stderr, status, 1, "there is no pre-commit on this machine")
}

func TestHooksThatCannotBeInstalledAreToldWithTheReasonAndNoAnswerIsKept(t *testing.T) {
	checkout, root, calls := onANewHostWith(t, "echo 'Could not resolve host: github.com'; exit 3")

	seen, status := atATerminal(t, checkout, "y\n\n", "setup")

	checkSeen(t, seen, status, 1, "Wrote .gitignore\n", "Could not resolve host: github.com", "try again with: xp setup")
	checkHooksAnswer(t, root, "")
	checkCalls(t, calls, root+" install-hooks")
}

func TestTheFirstWriteTellsOnceAboutSetup(t *testing.T) {
	checkout, root, _ := onANewHostWith(t, "true")

	_, stderr, status := runXP(t, checkout, "create", "project", "feature-a")

	checkSeen(t, stderr, status, 0, "xp: the repository of the records was created in "+root, "run xp setup")
	if _, stderr, _ := runXP(t, checkout, "create", "iteration", "First"); stderr != "" {
		t.Errorf("the second write says %q, want nothing", stderr)
	}
}

func TestSetupOnTheSecondMachineFindsTheFilesOfTheRemote(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout, remote := gittest.NewCheckout(t, origin), filepath.Join(t.TempDir(), "records.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xp/config.toml")
	mustWrite(t, config, "remote = \""+remote+"\"\n"+gittest.Programs(t))
	mustRun(t, checkout, "setup", "--decline-hooks")
	mustWrite(t, config, "folder = \"~/second\"\n"+"remote = \""+remote+"\"\n"+gittest.Programs(t))

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "Created the repository", "Already there: .gitignore\n", "Already there: .pre-commit-config.yaml\n", "Already there: .markdownlint.yaml\n")
}

func TestSetupPreparesThePlaceOfTheProjectThatIsNamedOrOfTheOnlyOne(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout, other := gittest.NewCheckout(t, origin), filepath.Join(home, "other")
	mustWrite(t, filepath.Join(home, ".config/xp/config.toml"), "[projects.\"acme/sample/feature-a\"]\nfolder = \""+other+"\"\n"+gittest.Programs(t))

	mustRun(t, checkout, "setup", "--project", "feature-a", "--decline-hooks")
	mustRun(t, checkout, "create", "project", "feature-a")
	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "Already there: the repository of the records in "+other+"\n")
	if _, err := os.Stat(filepath.Join(home, ".local/share/xp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the general place: %v, want none", err)
	}
}
