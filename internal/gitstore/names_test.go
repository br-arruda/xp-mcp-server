package gitstore_test

import (
	"maps"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// withNamesThatGitQuotes gives two hosts and a name that git writes between quotes where it is not asked for it raw.
func withNamesThatGitQuotes(t *testing.T, test func(t *testing.T, here, there host, name string)) {
	t.Helper()
	names := []string{"ação"}
	if !system.Windows() {
		names = append(names, `the "a\b"`, "a\tb\nc\x01d")
	}
	for _, name := range names {
		t.Run(strings.Trim(strconv.QuoteToASCII(name), `"`), func(t *testing.T) {
			here, there, _ := twoHosts(t)
			test(t, here, there, name)
		})
	}
}

// makeProject writes by hand, since xp creates no name that Windows refuses.
func (h host) makeProject(t *testing.T, name string) {
	t.Helper()
	byHand(t, h.root, name+"/project.md", "---\n---\n")
	byHand(t, h.root, name+"/it01/iteration.md", "---\ntitle: a\nstatus: open\n---\n")
	byHand(t, h.root, name+"/it01/S001.md", before)
}

func (h host) atRoot(t *testing.T) string {
	t.Helper()
	return h.git(t, "ls-tree", "-z", "--name-only", "HEAD")
}

func TestWhatHasANameThatGitQuotesStaysInItsPlaceWhenBothHostsHaveSomethingToJoin(t *testing.T) {
	withNamesThatGitQuotes(t, func(t *testing.T, here, there host, name string) {
		const spike = "sample/it01/K003/"
		byHand(t, here.root, spike+"README.md", spikeText)
		for _, side := range []string{"here", "there"} {
			byHand(t, here.root, spike+name+"/of "+side+".py", "old")
		}
		here.mustSync(t)
		there.mustSync(t)
		root := here.atRoot(t)
		for side, h := range map[string]host{"here": here, "there": there} {
			h.makeProject(t, side+" "+name)
			byHand(t, h.root, spike+name+"/of "+side+".py", "changed "+side)
			byHand(t, h.root, spike+"new "+side+" "+name+".py", "new "+side)
		}

		there.mustSync(t)
		here.mustSync(t)
		there.mustSync(t)

		checkSame(t, here, there)
		for _, h := range []host{here, there} {
			for _, side := range []string{"here", "there"} {
				checkContent(t, h.root, side+" "+name+"/it01/S001.md", before)
				checkContent(t, h.root, spike+name+"/of "+side+".py", "changed "+side)
				checkContent(t, h.root, spike+"new "+side+" "+name+".py", "new "+side)
			}
			if now := h.atRoot(t); now != root {
				t.Errorf("the root of the records has %q, want %q", now, root)
			}
		}
	})
}

func TestARecordThatTakesAnotherNumberKeepsItsNameThatGitQuotesAndSaysWhoHasTheNumber(t *testing.T) {
	withNamesThatGitQuotes(t, func(t *testing.T, here, there host, name string) {
		here.makeProject(t, name)
		here.mustSync(t)
		there.mustSync(t)
		for side, h := range map[string]host{"here": here, "there": there} {
			byHand(t, h.root, name+"/it01/K002/README.md", spikeText)
			byHand(t, h.root, name+"/it01/K002/"+name+".py", side)
		}
		byHand(t, here.root, name+"/it01/S003.md", dependingOn("after the spike", "[2]"))
		there.mustSync(t)

		out := here.mustSync(t)

		if len(out.Renumbered) != 1 || out.Renumbered[0].Project != "acme/repo/"+name || out.Renumbered[0].From != 2 || out.Renumbered[0].To != 4 {
			t.Fatalf("renumbered = %+v, want the spike 2 as 4", out.Renumbered)
		}
		if created := there.git(t, "rev-parse", "--short", "HEAD"); out.Renumbered[0].Created.SHA != created {
			t.Errorf("the number was created by %q, want %q", out.Renumbered[0].Created.SHA, created)
		}
		there.mustSync(t)
		checkSame(t, here, there)
		checkContent(t, there.root, name+"/it01/K002/"+name+".py", "there")
		checkContent(t, there.root, name+"/it01/K004/"+name+".py", "here")
		checkContent(t, there.root, name+"/it01/S003.md", dependingOn("after the spike", "[4]"))
	})
}

func TestWhatGitIgnoresFollowsASpikeOfAProjectWithAnAccent(t *testing.T) {
	const name = "ação"
	for does, changed := range map[string]string{
		"has nothing to send":     "",
		"has a change to join":    name + "/it01/S001.md",
		"has a conflict to solve": story,
	} {
		t.Run(does, func(t *testing.T) {
			here, there, _ := twoHosts(t)
			here.makeProject(t, name)
			byHand(t, here.root, name+"/it02/iteration.md", newIteration)
			byHand(t, here.root, name+"/it01/K002/README.md", spikeText)
			byHand(t, here.root, name+"/it01/K002/.gitignore", ".secret\n")
			byHand(t, here.root, name+"/it01/K002/.secret", "SECRET")
			here.mustSync(t)
			there.mustSync(t)
			if err := os.Rename(there.Path(name+"/it01/K002"), there.Path(name+"/it02/K002")); err != nil {
				t.Fatal(err)
			}
			byHand(t, there.root, story, titled("there"))
			there.mustSync(t)
			if changed != "" {
				byHand(t, here.root, changed, titled("here"))
			}

			if out := here.Sync(); len(out.Conflicts) > 0 {
				byHand(t, here.root, story, titled("both"))
				here.mustSync(t)
			}

			checkContent(t, here.root, name+"/it02/K002/.secret", "SECRET")
			if here.has(name + "/it01/K002") {
				t.Error("the old folder of the spike is still there")
			}
			checkStatus(t, here.root, "")
		})
	}
}

func TestAStartThatAnotherHostConcludedIsToldAlsoInAProjectWithANameThatGitQuotes(t *testing.T) {
	withNamesThatGitQuotes(t, func(t *testing.T, here, there host, name string) {
		here.makeProject(t, name)
		here.mustSync(t)
		there.mustSync(t)
		file := name + "/it01/S001.md"
		byHand(t, here.root, file, started(before, "laptop"))
		here.mustSync(t)
		byHand(t, there.root, file, strings.Replace(before, "status: pending", "status: done", 1))
		there.mustSync(t)

		out := here.mustSync(t)

		if len(out.Started) != 1 || out.Started[0].Project != "acme/repo/"+name || out.Started[0].Number != 1 || out.Started[0].Became != "done" {
			t.Errorf("Sync() = %+v, want it to tell that the story 1 was concluded there", out.Started)
		}
	})
}

func TestASecretAlreadyCommittedInAFileWithAnAccentRefusesNoOtherChangeByHand(t *testing.T) {
	store, root, _ := withHooks(t)
	const code = "sample/it01/K002/código.py"
	text := gittest.Secret + "\n"
	mustWrite(t, store.WithHooks(false), "spike", "sample/it01/K002/README.md", spikeText)
	mustWrite(t, store.WithHooks(false), "old", code, text)
	byHand(t, root, code, text+"more\n")

	mustWrite(t, store, "other", "sample/it01/S003.md", titled("other"))

	checkCommits(t, root, "other A sample/it01/S003.md")
	checkStatus(t, root, "")
}

func TestWhatOnlyReadsHasTheSameFilesWithANameThatGitQuotesWhileAnotherHoldsTheLock(t *testing.T) {
	gitstore.ReadAfter(t, 50*time.Millisecond)
	withNamesThatGitQuotes(t, func(t *testing.T, here, _ host, name string) {
		here.makeProject(t, name)
		byHand(t, here.root, name+"/it01/K002/README.md", spikeText)
		byHand(t, here.root, name+"/it01/K002/"+name+".py", "the code")
		here.git(t, "add", ".")
		here.git(t, "commit", "--quiet", "--message", "the project")
		files := []string{name + "/project.md", name + "/it01/S001.md", name + "/it01/K002/README.md", name + "/it01/K002/" + name + ".py"}
		want := readFiles(t, here.Store, files...)
		if len(want) != len(files) {
			t.Fatalf("with the lock free the files read are %q, want %q", want, files)
		}
		defer hold(t, here, "xp-lock")()

		read := readFiles(t, here.Briefly(&gitstore.Met{}), files...)

		if !maps.Equal(read, want) {
			t.Errorf("the files read are %q, want them as with the lock free, %q", read, want)
		}
	})
}
