package gitstore_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// checkNoBlobHas looks at every object, also those that no commit has.
func checkNoBlobHas(t *testing.T, root, secret string) {
	t.Helper()
	for line := range strings.Lines(gittest.Git(t, root, "cat-file", "--batch-all-objects", "--batch-check")) {
		if fields := strings.Fields(line); fields[1] == "blob" && strings.Contains(gittest.Git(t, root, "cat-file", "blob", fields[0]), secret) {
			t.Errorf("the object %s has what git ignores", fields[0])
		}
	}
}

func remoteOf(t *testing.T, h host) string {
	t.Helper()
	return h.git(t, "remote", "get-url", "origin")
}

func TestWhatGitIgnoresStaysOnTheDiskWhenAnotherHostTakesTheSpikeOut(t *testing.T) {
	for _, above := range []bool{false, true} {
		here, there := hostsWithSecret(t)
		if above {
			byHand(t, here.root, "sample/.gitignore", ".secret\n")
		}
		if err := os.RemoveAll(there.Path("sample/spikes/K003")); err != nil {
			t.Fatal(err)
		}
		there.mustSync(t)

		out := here.Sync()

		if stopped := out.Reason != ""; stopped == above {
			t.Errorf("Sync() = %+v with the rule above: %v", out, above)
		}
		mustWrite(t, here.Store, "after", story, titled("after"))
		checkContent(t, here.root, "sample/spikes/K003/.secret", "SECRET")
		checkNoBlobHas(t, here.root, "SECRET")
	}
}

func (h host) makeFolder(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(h.Path(path), 0o700); err != nil {
		t.Fatal(err)
	}
}

func hostsWithSecret(t *testing.T) (here, there host) {
	t.Helper()
	here, there, _ = twoHosts(t)
	mustWrite(t, here.Store, "create", "sample/spikes/K003/README.md", spikeText)
	byHand(t, here.root, "sample/spikes/K003/.gitignore", ".secret\n")
	here.mustSync(t)
	there.mustSync(t)
	byHand(t, here.root, "sample/spikes/K003/.secret", "SECRET")
	return here, there
}

// anotherTakesTheNumber leaves a spike here that has to go from K003 to K004.
func anotherTakesTheNumber(t *testing.T, here, there host) {
	t.Helper()
	mustWrite(t, there.Store, "create", "sample/spikes/K003/README.md", strings.Replace(spikeText, "# a", "# there", 1))
	there.mustSync(t)
	mustWrite(t, here.Store, "create", "sample/spikes/K003/README.md", spikeText)
}

func TestWhatGitIgnoresGoesWithItsSpikeWhenAnotherTakesItsNumber(t *testing.T) {
	here, there, remote := twoHosts(t)
	anotherTakesTheNumber(t, here, there)
	byHand(t, here.root, "sample/spikes/K003/.gitignore", ".secret\nbuilt/\n")
	byHand(t, here.root, "sample/spikes/K003/.secret", "SECRET")
	byHand(t, here.root, "sample/spikes/K003/built/a/b.bin", "SECRET too")

	here.mustSync(t)
	mustWrite(t, here.Store, "after", story, titled("after"))
	here.mustSync(t)

	checkContent(t, here.root, "sample/spikes/K004/.secret", "SECRET")
	checkContent(t, here.root, "sample/spikes/K004/built/a/b.bin", "SECRET too")
	checkStatus(t, here.root, "")
	checkNoBlobHas(t, here.root, "SECRET")
	checkNoBlobHas(t, remote, "SECRET")
	there.mustSync(t)
	checkSame(t, here, there)
}

func TestASyncStopsBeforeGitWouldSeeWhatItIgnored(t *testing.T) {
	const from, to = "sample/spikes/K003", "sample/spikes/K004"
	for file, rule := range map[string]string{
		"sample/spikes/.gitignore": "K003/.secret", "sample/.gitignore": "spikes/K003/.secret", ".gitignore": "sample/spikes/K003/.secret",
	} {
		t.Run("with the rule in "+file, func(t *testing.T) {
			here, there, remote := twoHosts(t)
			anotherTakesTheNumber(t, here, there)
			byHand(t, here.root, file, rule+"\n")
			byHand(t, here.root, from+"/.secret", "SECRET")
			mustWrite(t, here.Store, "mine", "sample/stories/S002.md", titled("mine"))
			was, sent := here.git(t, "rev-parse", "HEAD"), gittest.Git(t, remote, "rev-parse", "main")

			out := here.Sync()

			for _, part := range []string{here.Path(from + "/.secret"), here.Path(to + "/.secret"), ".gitignore of the spike", "move them out of the spike", "run xp sync"} {
				if !strings.Contains(out.Reason, part) {
					t.Errorf("Sync() says %q, want %q", out.Reason, part)
				}
			}
			if out.Waiting == 0 || here.git(t, "rev-parse", "HEAD") != was || gittest.Git(t, remote, "rev-parse", "main") != sent {
				t.Errorf("Sync() = %+v, want nothing changed nor sent", out)
			}
			checkContent(t, here.root, from+"/.secret", "SECRET")
			mustWrite(t, here.Store, "while stopped", story, titled("while stopped"))
			if out := here.Exchange(); out.Reason == "" {
				t.Error("the next command says nothing of what stopped")
			}
			checkNoBlobHas(t, here.root, "SECRET")

			byHand(t, here.root, from+"/.gitignore", ".secret\n")
			here.mustSync(t)
			mustWrite(t, here.Store, "after", story, titled("after"))
			here.mustSync(t)
			there.mustSync(t)
			checkContent(t, here.root, to+"/.secret", "SECRET")
			checkContent(t, there.root, "sample/stories/S002.md", titled("mine"))
			checkNoBlobHas(t, here.root, "SECRET")
			checkNoBlobHas(t, remote, "SECRET")
		})
	}
}

func TestWhatGitIgnoresArrivesAlsoWhenTheCommandIsKilledHalfWay(t *testing.T) {
	here, there, remote := twoHosts(t)
	anotherTakesTheNumber(t, here, there)
	byHand(t, here.root, "sample/spikes/K003/.gitignore", ".secret\n")
	byHand(t, here.root, "sample/spikes/K003/.secret", "SECRET")
	t.Run("killed", func(t *testing.T) {
		gittest.BeforeGit(t, "read-tree -i -m", standin.KillTheCaller)
		if err := syncProcess(here, remote).Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})

	mustWrite(t, here.Store, "after", story, titled("after"))

	checkContent(t, here.root, "sample/spikes/K004/.secret", "SECRET")
	here.mustSync(t)
	checkNoBlobHas(t, here.root, "SECRET")
	checkNoBlobHas(t, remote, "SECRET")
}

func TestNoEmptyFolderIsLeftWhereAnotherHostTookTheSpikeFrom(t *testing.T) {
	here, there := hostsWithSecret(t)
	here.remove(t, "sample/spikes/K003/.secret")
	here.makeFolder(t, "sample/spikes/K003/.venv/include")
	here.makeFolder(t, "sample/spikes/K003/tmp/a")
	if err := os.RemoveAll(there.Path("sample/spikes/K003")); err != nil {
		t.Fatal(err)
	}
	there.mustSync(t)

	here.mustSync(t)

	if here.has("sample/spikes/K003") {
		t.Error("the folder of the spike is still there")
	}
}

func TestWhenTheRuleWasTakenOutTheFileMovedOutOfTheSpikeLetsTheSyncGoOn(t *testing.T) {
	here, there := hostsWithSecret(t)
	there.remove(t, "sample/spikes/K003/.gitignore")
	there.mustSync(t)
	for range 2 {
		if out := here.Sync(); !strings.Contains(out.Reason, here.Path("sample/spikes/K003/.secret")) || !strings.Contains(out.Reason, "or, when it is already there, move them out of the spike, and run xp sync") {
			t.Fatalf("Sync() = %+v, want the file and the way that always works", out)
		}
	}

	here.move(t, "spikes/K003/.secret", ".secret")
	here.mustSync(t)
	mustWrite(t, here.Store, "after", story, titled("after"))
	here.mustSync(t)

	checkContent(t, here.root, "sample/.secret", "SECRET")
	checkNoBlobHas(t, here.root, "SECRET")
}

func TestARepositoryInsideASpikeThatAnotherHostTookOutStaysWhole(t *testing.T) {
	for _, isCleaned := range []bool{false, true} {
		t.Run(fmt.Sprintf("after git gc %v", isCleaned), func(t *testing.T) {
			here, there := hostsWithSecret(t)
			here.remove(t, "sample/spikes/K003/.secret")
			const place = "sample/spikes/K003"
			gittest.Git(t, here.Path(place), "init", "--quiet", "another")
			byHand(t, here.root, place+"/another/code.txt", "SECRET")
			if isCleaned {
				another := here.Path(place + "/another")
				gittest.Git(t, another, "add", "code.txt")
				gittest.Git(t, another, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--message", "a")
				gittest.Git(t, another, "gc", "--quiet")
			}
			if err := os.RemoveAll(there.Path(place)); err != nil {
				t.Fatal(err)
			}
			there.mustSync(t)

			here.mustSync(t)

			if top := gittest.Git(t, here.Path(place+"/another"), "rev-parse", "--show-prefix"); top != "\n" {
				t.Errorf("git sees %q above the repository of the person, want it to be its own", top)
			}
			mustWrite(t, here.Store, "after", story, titled("after"))
			here.mustSync(t)
			checkContent(t, here.root, place+"/another/code.txt", "SECRET")
			checkNoBlobHas(t, here.root, "SECRET")
		})
	}
}

// mergeThatLosesTheRule leaves a merge to solve in the .gitignore that hides the secret of this host, solved without the rule.
func mergeThatLosesTheRule(t *testing.T) (here, there host) {
	t.Helper()
	const rules = "sample/spikes/K003/.gitignore"
	here, there = hostsWithSecret(t)
	byHand(t, there.root, rules, ".secret\nthere/\n")
	there.mustSync(t)
	byHand(t, here.root, rules, ".secret\nhere/\n")
	if out := here.Sync(); len(out.Conflicts) != 1 {
		t.Fatalf("Sync() = %+v, want a merge to solve", out)
	}
	byHand(t, here.root, rules, "here/\nthere/\n")
	return here, there
}

func TestAMergeSolvedWithoutTheRuleThatHidASecretStaysOpen(t *testing.T) {
	here, there := mergeThatLosesTheRule(t)
	remote := remoteOf(t, here)
	was, sent := here.git(t, "rev-parse", "HEAD"), gittest.Git(t, remote, "rev-parse", "main")

	for range 2 {
		out := here.Sync()

		checkNoBlobHas(t, remote, "SECRET")
		if !strings.Contains(out.Reason, here.Path("sample/spikes/K003/.secret")) || !strings.Contains(out.Reason, ".gitignore of the spike") {
			t.Errorf("Sync() = %+v, want it to name what git would see", out)
		}
		if out.Concluded || !here.IsMerging() || here.git(t, "rev-parse", "HEAD") != was || gittest.Git(t, remote, "rev-parse", "main") != sent {
			t.Errorf("Sync() = %+v, want the merge open and nothing sent", out)
		}
	}
	checkNoBlobHas(t, here.root, "SECRET")

	byHand(t, here.root, "sample/spikes/K003/.gitignore", ".secret\nhere/\nthere/\n")
	here.mustSync(t)
	mustWrite(t, here.Store, "after", story, titled("after"))
	here.mustSync(t)
	there.mustSync(t)
	checkSame(t, here, there)
	checkContent(t, here.root, "sample/spikes/K003/.secret", "SECRET")
	checkNoBlobHas(t, remote, "SECRET")
}

func TestAMergeConcludedWithGitWithoutTheRuleThatHidASecretStopsTheNextCommand(t *testing.T) {
	here, _ := mergeThatLosesTheRule(t)
	remote := remoteOf(t, here)
	here.git(t, "add", "projects/sample/spikes/K003/.gitignore")
	here.git(t, "commit", "--quiet", "--message", "mine")

	err := write(here.Store, "after", story, titled("after"))
	out := here.Sync()

	for _, said := range []string{fmt.Sprint(err), out.Reason} {
		if !strings.Contains(said, here.Path("sample/spikes/K003/.secret")) {
			t.Errorf("it says %q, want it to name what git sees now", said)
		}
	}
	checkNoBlobHas(t, here.root, "SECRET")
	checkNoBlobHas(t, remote, "SECRET")

	here.move(t, "spikes/K003/.secret", "../../secret")
	mustWrite(t, here.Store, "after", story, titled("after"))
	here.mustSync(t)
	checkNoBlobHas(t, remote, "SECRET")
}
