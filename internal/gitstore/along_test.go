package gitstore_test

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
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

func moveTo(iteration string) func(*testing.T, host) {
	return func(t *testing.T, h host) {
		t.Helper()
		if err := h.Write("sample", func(_ fs.FS) (gitstore.Change, error) {
			return gitstore.Change{Message: "move", Moves: []records.Move{{From: "sample/it01/K003", To: "sample/" + iteration + "/K003"}}}, nil
		}, noAnswer); err != nil {
			t.Fatal(err)
		}
	}
}

const newIteration = "---\ntitle: X\nstatus: open\n---\n"

// Each is what happens on the two hosts, with a secret in one place of this one that goes to another.
var arrivals = map[string]struct {
	before   func(t *testing.T, here, there host)
	from, to string
}{
	"another spike has its number": {func(t *testing.T, here, there host) {
		mustWrite(t, there.Store, "create", "sample/it01/K003/README.md", strings.Replace(spikeText, "title: a", "title: there", 1))
		there.mustSync(t)
		mustWrite(t, here.Store, "create", "sample/it01/K003/README.md", spikeText)
	}, "sample/it01/K003", "sample/it01/K004"},
	"its iteration gets another number": {func(t *testing.T, here, there host) {
		mustWrite(t, there.Store, "create", "sample/it03/iteration.md", strings.Replace(newIteration, "X", "there", 1))
		there.mustSync(t)
		mustWrite(t, here.Store, "create", "sample/it03/iteration.md", strings.Replace(newIteration, "X", "here", 1))
		mustWrite(t, here.Store, "create", "sample/it03/K003/README.md", spikeText)
	}, "sample/it03/K003", "sample/it04/K003"},
	"another host moves it": {func(t *testing.T, here, there host) {
		mustWrite(t, here.Store, "create", "sample/it02/iteration.md", newIteration)
		mustWrite(t, here.Store, "create", "sample/it01/K003/README.md", spikeText)
		here.mustSync(t)
		there.mustSync(t)
		moveTo("it02")(t, there)
		there.mustSync(t)
	}, "sample/it01/K003", "sample/it02/K003"},
}

func TestWhatGitIgnoresGoesWithItsSpikeWhenAnotherHostMovesItOrTakesItsNumber(t *testing.T) {
	for name, arrival := range arrivals {
		t.Run(name, func(t *testing.T) {
			here, there, remote := twoHosts(t)
			arrival.before(t, here, there)
			byHand(t, here.root, arrival.from+"/.gitignore", ".secret\nbuilt/\n")
			byHand(t, here.root, arrival.from+"/.secret", "SECRET")
			byHand(t, here.root, arrival.from+"/built/a/b.bin", "SECRET too")

			here.mustSync(t)
			mustWrite(t, here.Store, "after", story, titled("after"))
			here.mustSync(t)

			checkContent(t, here.root, arrival.to+"/.secret", "SECRET")
			checkContent(t, here.root, arrival.to+"/built/a/b.bin", "SECRET too")
			if name == "another host moves it" && here.has(arrival.from) {
				t.Error("the old folder of the spike is still there")
			}
			checkStatus(t, here.root, "")
			checkNoBlobHas(t, here.root, "SECRET")
			checkNoBlobHas(t, remote, "SECRET")
			there.mustSync(t)
			checkSame(t, here, there)
		})
	}
}

// Each is where a rule that ignores the secret of an arrival stays behind when the spike goes:
// the folder of an iteration that gets another number goes along with it, and only another spike takes its number.
var rulesLeftBehind = map[string][]string{
	"another spike has its number":      {"sample/it01/.gitignore", "sample/.gitignore", ".gitignore", "sample/it01/K003/.gitignore of the number"},
	"its iteration gets another number": {"sample/.gitignore", ".gitignore"},
	"another host moves it":             {"sample/it01/.gitignore", "sample/.gitignore", ".gitignore"},
}

func TestASyncStopsBeforeGitWouldSeeWhatItIgnored(t *testing.T) {
	for name, arrival := range arrivals {
		if len(rulesLeftBehind[name]) == 0 {
			t.Errorf("no rule is left behind when %s", name)
		}
		for _, outside := range rulesLeftBehind[name] {
			t.Run(name+" with the rule in "+outside, func(t *testing.T) {
				here, there, remote := twoHosts(t)
				arrival.before(t, here, there)
				rule := strings.TrimPrefix(arrival.from+"/.secret", strings.TrimSuffix(outside, ".gitignore"))
				file, isNumber := strings.CutSuffix(outside, "/K003/.gitignore of the number")
				if isNumber {
					file, rule = file+"/.gitignore", "K00[0-3]/**/.secret\nK00[0-3]/.secret"
				}
				byHand(t, here.root, file, rule+"\n")
				byHand(t, here.root, arrival.from+"/.secret", "SECRET")
				mustWrite(t, here.Store, "mine", "sample/it01/S002.md", titled("mine"))
				was, sent := here.git(t, "rev-parse", "HEAD"), gittest.Git(t, remote, "rev-parse", "main")

				out := here.Sync()

				for _, part := range []string{here.Path(arrival.from + "/.secret"), here.Path(arrival.to + "/.secret"), ".gitignore of the spike", "move them out of the spike", "run xp sync"} {
					if !strings.Contains(out.Reason, part) {
						t.Errorf("Sync() says %q, want %q", out.Reason, part)
					}
				}
				if out.Waiting == 0 || here.git(t, "rev-parse", "HEAD") != was || gittest.Git(t, remote, "rev-parse", "main") != sent {
					t.Errorf("Sync() = %+v, want nothing changed nor sent", out)
				}
				checkContent(t, here.root, arrival.from+"/.secret", "SECRET")
				checkStatus(t, here.root, "?? acme/repo/"+file+"\n")
				mustWrite(t, here.Store, "while stopped", story, titled("while stopped"))
				if out := here.Exchange(); out.Reason == "" {
					t.Error("the next command says nothing of what stopped")
				}
				checkNoBlobHas(t, here.root, "SECRET")

				byHand(t, here.root, arrival.from+"/.gitignore", ".secret\n")
				here.mustSync(t)
				mustWrite(t, here.Store, "after", story, titled("after"))
				here.mustSync(t)
				there.mustSync(t)
				checkContent(t, here.root, arrival.to+"/.secret", "SECRET")
				checkContent(t, there.root, "sample/it01/S002.md", titled("mine"))
				checkNoBlobHas(t, here.root, "SECRET")
				checkNoBlobHas(t, remote, "SECRET")
			})
		}
	}
}

// Each says whether the secret of an arrival may also stay in the old folder when the command is killed:
// only a spike that another host moved leaves a folder that this one goes from.
var secretStaysBehind = map[string][]bool{
	"another spike has its number":      {false},
	"its iteration gets another number": {false},
	"another host moves it":             {false, true},
}

func TestWhatGitIgnoresArrivesAlsoWhenTheCommandIsKilledHalfWay(t *testing.T) {
	for name, arrival := range arrivals {
		if len(secretStaysBehind[name]) == 0 {
			t.Errorf("nothing says where the secret is when %s", name)
		}
		for _, stays := range secretStaysBehind[name] {
			here, there, remote := twoHosts(t)
			arrival.before(t, here, there)
			byHand(t, here.root, arrival.from+"/.gitignore", ".secret\n")
			byHand(t, here.root, arrival.from+"/.secret", "SECRET")
			t.Run(name, func(t *testing.T) {
				gittest.BeforeGit(t, "read-tree -i -m", standin.KillTheCaller)
				if err := syncProcess(here, remote).Run(); err == nil {
					t.Fatal("the command was not killed")
				}
			})
			if stays {
				// As when it was killed before this one went.
				if err := os.MkdirAll(here.Path(arrival.from), 0o700); err != nil {
					t.Fatal(err)
				}
				here.move(t, strings.TrimPrefix(arrival.to, "sample/")+"/.secret", strings.TrimPrefix(arrival.from, "sample/")+"/.secret")
			}

			mustWrite(t, here.Store, "after", story, titled("after"))

			checkContent(t, here.root, arrival.to+"/.secret", "SECRET")
			here.mustSync(t)
			checkNoBlobHas(t, here.root, "SECRET")
			checkNoBlobHas(t, remote, "SECRET")
		}
	}
}

func TestWhatGitIgnoresGoesWithASpikeThatBothHostsMovedToWhereThePersonLeavesIt(t *testing.T) {
	for _, removed := range []string{"it02", "it03"} {
		here, there := hostsWithSecret(t)
		moveTo("it02")(t, here)
		moveTo("it03")(t, there)
		there.mustSync(t)

		if out := here.Sync(); len(out.Conflicts) == 0 {
			t.Fatalf("Sync() = %+v, want a merge to solve", out)
		}
		checkContent(t, here.root, "sample/it02/K003/.secret", "SECRET")
		here.git(t, "rm", "-r", "-f", "--quiet", "acme/repo/sample/"+removed+"/K003")
		here.mustSync(t)

		kept := map[string]string{"it02": "it03", "it03": "it02"}[removed]
		mustWrite(t, here.Store, "after", story, titled("after"))
		here.mustSync(t)
		checkContent(t, here.root, "sample/"+kept+"/K003/.secret", "SECRET")
		if here.has("sample/" + removed + "/K003") {
			t.Error("the place that the person took out is still there")
		}
		checkNoBlobHas(t, here.root, "SECRET")
		checkNoBlobHas(t, remoteOf(t, here), "SECRET")
	}
}

func hostsWithSecret(t *testing.T) (here, there host) {
	t.Helper()
	here, there, _ = twoHosts(t)
	for _, iteration := range []string{"it02", "it03"} {
		mustWrite(t, here.Store, "create", "sample/"+iteration+"/iteration.md", newIteration)
	}
	mustWrite(t, here.Store, "create", "sample/it01/K003/README.md", spikeText)
	byHand(t, here.root, "sample/it01/K003/.gitignore", ".secret\n")
	here.mustSync(t)
	there.mustSync(t)
	byHand(t, here.root, "sample/it01/K003/.secret", "SECRET")
	return here, there
}

func TestAMergeThatIsLeftFindsWhatGitIgnoresWhereItWas(t *testing.T) {
	here, there := hostsWithSecret(t)
	moveTo("it02")(t, there)
	mustWrite(t, there.Store, "title", story, titled("there"))
	there.mustSync(t)
	mustWrite(t, here.Store, "title", story, titled("here"))

	if out := here.Sync(); len(out.Conflicts) != 1 {
		t.Fatalf("Sync() = %+v, want a merge to solve", out)
	}
	here.git(t, "merge", "--abort")
	mustWrite(t, here.Store, "after", "sample/it01/S002.md", titled("after"))
	checkContent(t, here.root, "sample/it01/K003/.secret", "SECRET")
	checkNoBlobHas(t, here.root, "SECRET")

	here.Sync()
	byHand(t, here.root, story, titled("both"))
	here.mustSync(t)
	checkContent(t, here.root, "sample/it02/K003/.secret", "SECRET")
	checkNoBlobHas(t, here.root, "SECRET")
}

func TestWhatGitIgnoresIsPutOverNothingInItsNewPlace(t *testing.T) {
	here, there := hostsWithSecret(t)
	moveTo("it02")(t, there)
	there.mustSync(t)
	byHand(t, here.root, "sample/.gitignore", ".secret\n")
	byHand(t, here.root, "sample/it02/K003/.secret", "another")

	out := here.Sync()

	if !strings.Contains(out.Reason, here.Path("sample/it02/K003/.secret")) || !strings.Contains(out.Reason, "run xp sync") {
		t.Errorf("Sync() = %+v, want it to name what is in the way", out)
	}
	checkContent(t, here.root, "sample/it01/K003/.secret", "SECRET")
	checkContent(t, here.root, "sample/it02/K003/.secret", "another")
}

func TestWhatGitIgnoresStaysOnTheDiskWhenAnotherHostTakesTheSpikeOut(t *testing.T) {
	for _, above := range []bool{false, true} {
		here, there := hostsWithSecret(t)
		if above {
			byHand(t, here.root, "sample/.gitignore", ".secret\n")
		}
		if err := os.RemoveAll(there.Path("sample/it01/K003")); err != nil {
			t.Fatal(err)
		}
		there.mustSync(t)

		out := here.Sync()

		if stopped := out.Reason != ""; stopped == above {
			t.Errorf("Sync() = %+v with the rule above: %v", out, above)
		}
		mustWrite(t, here.Store, "after", story, titled("after"))
		checkContent(t, here.root, "sample/it01/K003/.secret", "SECRET")
		checkNoBlobHas(t, here.root, "SECRET")
	}
}

func (h host) makeFolder(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(h.Path(path), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestNoEmptyFolderIsLeftWhereAnotherHostTookTheSpikeFrom(t *testing.T) {
	for name, gone := range map[string]bool{"moved": false, "taken out": true} {
		for _, secret := range []string{"", "/.venv/bin/key"} {
			if gone && secret != "" {
				continue
			}
			t.Run(name+secret, func(t *testing.T) {
				here, there := hostsWithSecret(t)
				here.remove(t, "sample/it01/K003/.secret")
				byHand(t, here.root, "sample/it01/K003/.gitignore", ".secret\n.venv/\n")
				here.mustSync(t)
				there.mustSync(t)
				here.makeFolder(t, "sample/it01/K003/.venv/include")
				here.makeFolder(t, "sample/it01/K003/tmp/a")
				if secret != "" {
					byHand(t, here.root, "sample/it01/K003"+secret, "SECRET")
				}
				if gone {
					if err := os.RemoveAll(there.Path("sample/it01/K003")); err != nil {
						t.Fatal(err)
					}
				} else {
					moveTo("it02")(t, there)
					// A file that arrives where this host has an empty folder.
					byHand(t, there.root, "sample/it02/K003/tmp", "a file")
				}
				there.mustSync(t)

				here.mustSync(t)

				if here.has("sample/it01/K003") || !here.has("sample/it01/iteration.md") {
					t.Error("the old folder of the spike is still there")
				}
				if secret != "" {
					checkContent(t, here.root, "sample/it02/K003"+secret, "SECRET")
				}
			})
		}
	}
}

func TestWhenTheRuleWasTakenOutTheFileMovedOutOfTheSpikeLetsTheSyncGoOn(t *testing.T) {
	here, there := hostsWithSecret(t)
	there.remove(t, "sample/it01/K003/.gitignore")
	moveTo("it02")(t, there)
	there.mustSync(t)
	for range 2 {
		if out := here.Sync(); !strings.Contains(out.Reason, here.Path("sample/it01/K003/.secret")) || !strings.Contains(out.Reason, "or, when it is already there, move them out of the spike, and run xp sync") {
			t.Fatalf("Sync() = %+v, want the file and the way that always works", out)
		}
	}

	here.move(t, "it01/K003/.secret", "it01/.secret")
	here.mustSync(t)
	mustWrite(t, here.Store, "after", story, titled("after"))
	here.mustSync(t)

	checkContent(t, here.root, "sample/it01/.secret", "SECRET")
	checkNoBlobHas(t, here.root, "SECRET")
}

func TestAMergeThatThePersonConcludedWithGitIsCompletedByTheNextCommand(t *testing.T) {
	for name, next := range map[string]func(t *testing.T, here host){
		"a write": func(t *testing.T, here host) {
			mustWrite(t, here.Store, "after", "sample/it01/S002.md", titled("after"))
		},
		"a sync": func(t *testing.T, here host) { here.mustSync(t) },
	} {
		for _, both := range []bool{false, true} {
			here, there := hostsWithSecret(t)
			moveTo("it02")(t, there)
			mustWrite(t, there.Store, "title", story, titled("there"))
			there.mustSync(t)
			mustWrite(t, here.Store, "title", story, titled("here"))
			from := "sample/it01/K003"
			if both {
				moveTo("it03")(t, here)
				from = "sample/it03/K003"
			}
			if out := here.Sync(); len(out.Conflicts) == 0 || !strings.Contains(out.Reason, "and not git add -A") {
				t.Fatalf("Sync() = %+v, want a merge to solve with xp sync", out)
			}
			byHand(t, here.root, story, titled("both"))
			here.git(t, "add", "acme/repo/"+story)
			if both {
				here.git(t, "add", "acme/repo/sample/it02/K003/README.md", "acme/repo/sample/it02/K003/.gitignore")
				here.git(t, "rm", "-r", "-f", "--quiet", "acme/repo/"+from)
			}
			here.git(t, "commit", "--quiet", "--message", "mine")
			checkContent(t, here.root, from+"/.secret", "SECRET")

			next(t, here)

			checkContent(t, here.root, "sample/it02/K003/.secret", "SECRET")
			if here.has(from) {
				t.Errorf("after %s the old folder is still there", name)
			}
			here.mustSync(t)
			checkNoBlobHas(t, here.root, "SECRET")
		}
	}
}

func TestARepositoryInsideASpikeGoesWholeOrStaysWhole(t *testing.T) {
	for _, takenOut := range []bool{false, true} {
		for _, isCleaned := range []bool{false, true} {
			t.Run(fmt.Sprintf("taken out %v, after git gc %v", takenOut, isCleaned), func(t *testing.T) {
				here, there := hostsWithSecret(t)
				here.remove(t, "sample/it01/K003/.secret")
				place := "sample/it01/K003"
				gittest.Git(t, here.Path(place), "init", "--quiet", "another")
				byHand(t, here.root, place+"/another/code.txt", "SECRET")
				if isCleaned {
					another := here.Path(place + "/another")
					gittest.Git(t, another, "add", "code.txt")
					gittest.Git(t, another, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--message", "a")
					gittest.Git(t, another, "gc", "--quiet")
				}
				if takenOut {
					if err := os.RemoveAll(there.Path(place)); err != nil {
						t.Fatal(err)
					}
				} else {
					moveTo("it02")(t, there)
					place = "sample/it02/K003"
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
}

func TestARepositoryInTheNewPlaceIsNotJoinedWithAFolderOfItsName(t *testing.T) {
	here, there := hostsWithSecret(t)
	byHand(t, here.root, "sample/it01/K003/another/.secret", "SECRET")
	gittest.Git(t, "", "init", "--quiet", here.Path("sample/it02/K003/another"))
	moveTo("it02")(t, there)
	there.mustSync(t)

	here.Sync()

	checkContent(t, here.root, "sample/it01/K003/another/.secret", "SECRET")
	if here.has("sample/it02/K003/another/.secret") {
		t.Error("the repository of the person got a file of another folder")
	}
}
