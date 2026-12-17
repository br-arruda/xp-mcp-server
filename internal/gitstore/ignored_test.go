package gitstore_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const spikeFolder = "sample/it01/K002"

// Each is ignored by another rule: of the spike, of a folder above it and of the person, for all their repositories.
var secrets = []string{"/.secret", "/generated/x.pyc", "/above.token", "/lib/of-the-person.token"}

// twoIterationsWithSecrets has them beside the code of the spike 2, which also has a file that git has against a rule.
func twoIterationsWithSecrets(t *testing.T) (gitstore.Store, string) {
	t.Helper()
	store, root := twoIterationsWithASpike(t)
	addSecrets(t, root, spikeFolder)
	mustWrite(t, store, "more", story, before+"more\n")
	return store, root
}

func addSecrets(t *testing.T, root, spikeFolder string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "git", "ignore"), "of-the-person.token\n")
	byHand(t, root, "sample/.gitignore", "above.token\n")
	byHand(t, root, spikeFolder+"/.gitignore", ".secret\ngenerated/\n*.kept\n")
	byHand(t, root, spikeFolder+"/a.kept", "kept")
	gittest.Git(t, root, "add", "--force", "acme/repo/"+spikeFolder+"/a.kept")
	for _, secret := range secrets {
		byHand(t, root, spikeFolder+secret, "SECRET")
	}
}

func checkSecrets(t *testing.T, root, folder string) {
	t.Helper()
	for _, secret := range secrets {
		checkContent(t, root, folder+secret, "SECRET")
	}
	checkNotCommitted(t, root, "SECRET")
}

func checkNotCommitted(t *testing.T, root, secret string) {
	t.Helper()
	if log := gittest.Git(t, root, "log", "--all", "-m", "--text", "-S"+secret, "--name-only", "--format=%s"); log != "" {
		t.Errorf("the history has what git ignores:\n%s", log)
	}
}

func heldIn(t *testing.T, root, folder string) []string {
	t.Helper()
	held := gittest.Git(t, filepath.Join(root, "acme/repo", folder), "ls-tree", "-r", "--name-only", "HEAD", ".")
	return strings.Fields(held)
}

func TestWhatGitIgnoresBesideASpikeIsNeverCommittedWhoeverMadeTheRule(t *testing.T) {
	_, root := twoIterationsWithSecrets(t)

	checkSecrets(t, root, spikeFolder)
	if held, want := heldIn(t, root, spikeFolder), []string{".gitignore", "README.md", "a.kept", "old/main.go"}; !slices.Equal(held, want) {
		t.Errorf("git has %v, want %v, with what it had against the rule", held, want)
	}
}

func TestNoWriteTakesCodeThatGitIgnores(t *testing.T) {
	for _, file := range []string{spikeFolder + "/.secret", spikeFolder + "/lib/.secret", spikeFolder + "/of-the-person.token", spikeFolder + "/[a].kept"} {
		store, root := twoIterationsWithSecrets(t)
		was := commits(t, root)

		err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
			_, _ = fs.ReadFile(tree, file)
			return gitstore.Change{Message: "secret", Files: []records.File{{Path: file, Content: []byte("SECRET 2")}}}, nil
		}, noAnswer)

		if err == nil || !strings.Contains(err.Error(), "git ignores "+store.Path(file)) {
			t.Errorf("Write() of %s error = %v, want it to name the file", file, err)
		}
		checkSecrets(t, root, spikeFolder)
		checkCommits(t, root, was...)
	}
}

func TestCodeThatGitHasAgainstARuleIsStillWritten(t *testing.T) {
	store, root := twoIterationsWithSecrets(t)

	mustWrite(t, store, "kept", spikeFolder+"/a.kept", "changed")
	byHand(t, root, spikeFolder+"/a.kept", "changed by hand")
	mustWrite(t, store, "more", story, before)

	checkNotCommitted(t, root, "SECRET")
	if log := commits(t, root); log[1] != "sample it01: K002 changed by hand M "+spikeFolder+"/a.kept" || log[2] != "kept M "+spikeFolder+"/a.kept" {
		t.Errorf("commits = %q, want both changes", log[:3])
	}
}

func moveSpike(tree fs.FS) (gitstore.Change, error) {
	content, err := fs.ReadFile(tree, spikeFolder+"/README.md")
	return gitstore.Change{
		Message: "move", Moves: []records.Move{{From: spikeFolder, To: "sample/it02/K002"}},
		Files: []records.File{{Path: "sample/it02/K002/README.md", Content: append(content, "more\n"...)}},
	}, err
}

func TestWhatGitIgnoresGoesAlongWhenTheSpikeMovesAndIsStillNotCommitted(t *testing.T) {
	store, root := twoIterationsWithSecrets(t)

	if err := store.Write("sample", moveSpike, noAnswer); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, store, "after", story, before)

	checkSecrets(t, root, "sample/it02/K002")
	if held := heldIn(t, root, "sample/it02/K002"); !slices.Contains(held, "a.kept") || len(held) != 4 {
		t.Errorf("git has %v, want the code that it had", held)
	}
}

func TestASpikeDoesNotMoveToWhereGitWouldSeeWhatItIgnored(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	byHand(t, root, "sample/it01/.gitignore", ".secret\n")
	byHand(t, root, spikeFolder+"/.secret", "SECRET")

	err := store.Write("sample", moveSpike, noAnswer)

	if err == nil || !strings.Contains(err.Error(), store.Path("sample/it02/K002/.secret")) || !strings.Contains(err.Error(), ".gitignore of the spike") {
		t.Errorf("Write() error = %v, want it to name the file and what to do", err)
	}
	checkContent(t, root, spikeFolder+"/.secret", "SECRET")
	checkStatus(t, root, "?? acme/repo/sample/it01/.gitignore\n")
	byHand(t, root, spikeFolder+"/.gitignore", ".secret\n")
	if err := store.Write("sample", moveSpike, noAnswer); err != nil {
		t.Errorf("Write() with the rule in the spike error = %v", err)
	}
	mustWrite(t, store, "after", story, before+"after\n")
	checkNotCommitted(t, root, "SECRET")
}

func TestCodeThatThePersonTookOutOfGitAndIgnoresStaysOut(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	byHand(t, root, spikeFolder+"/.gitignore", "main.go\n")
	gittest.Git(t, root, "rm", "--cached", "--quiet", "acme/repo/"+spikeFolder+"/old/main.go")
	byHand(t, root, spikeFolder+"/old/main.go", "SECRET")

	mustWrite(t, store, "after", story, before+"after\n")

	checkContent(t, root, spikeFolder+"/old/main.go", "SECRET")
	checkNotCommitted(t, root, "SECRET")
	checkStatus(t, root, "")
	if log := commits(t, root); log[2] != "sample: code that git ignores taken out by hand D "+spikeFolder+"/old/main.go" {
		t.Errorf("commits = %q, want one that takes the file out", log[:3])
	}
}

func TestWhatGitIgnoresStaysOutOfAMergeAndOfTheRemote(t *testing.T) {
	const spike = "sample/it01/K003"
	here, there := inConflict(t)
	mustWrite(t, here.Store, "create spike", spike+"/README.md", spikeText)
	mustWrite(t, here.Store, "code", spike+"/config", "a")
	addSecrets(t, here.root, spike)
	here.Sync()
	byHand(t, here.root, story, dated("both", "pending", "2026-01-02", "a"))
	// In the open merge, the person takes out of git a file that has a secret now.
	here.git(t, "rm", "--cached", "--quiet", "acme/repo/"+spike+"/config")
	gittest.WriteFile(t, filepath.Join(here.root, ".git/info/exclude"), "config\n")
	byHand(t, here.root, spike+"/config", "SECRET")

	if out := here.mustSync(t); !out.Concluded {
		t.Errorf("Sync() = %+v, want the merge concluded", out)
	}

	there.mustSync(t)
	checkSecrets(t, here.root, spike)
	checkContent(t, here.root, spike+"/config", "SECRET")
	checkNotCommitted(t, there.root, "SECRET")
	if held, want := heldIn(t, there.root, spike), []string{".gitignore", "README.md", "a.kept"}; !slices.Equal(held, want) {
		t.Errorf("the other host has %v, want %v", held, want)
	}
}

func TestWhatGitIgnoresGoesAlongWhenTheSpikeGetsAnotherNumber(t *testing.T) {
	here, there, _ := twoHosts(t)
	for _, h := range []host{there, here} {
		mustWrite(t, h.Store, "create 3", "sample/it01/K003/README.md", strings.Replace(spikeText, "title: ", "title: "+h.root, 1))
	}
	there.mustSync(t)
	byHand(t, here.root, "sample/it01/K003/.gitignore", ".secret\n")
	byHand(t, here.root, "sample/it01/K003/.secret", "SECRET")

	here.mustSync(t)
	mustWrite(t, here.Store, "after", story, titled("after"))
	here.mustSync(t)

	checkContent(t, here.root, "sample/it01/K004/.secret", "SECRET")
	checkNotCommitted(t, here.root, "SECRET")
}
