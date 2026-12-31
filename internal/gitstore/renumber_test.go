package gitstore_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestOfTwoItemsWithOneNumberTheOneNotSentYetTakesTheNextFreeOne(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "create 3", "sample/stories/S003.md", titled("three from there"))
	mustWrite(t, there.Store, "create 4", "sample/spikes/K004/README.md", spikeText)
	there.mustExchange(t)
	created := there.git(t, "rev-parse", "--short", "HEAD~1")
	mustWrite(t, here.Store, "create 3", "sample/spikes/K003/README.md", spikeText)
	byHand(t, here.root, "sample/spikes/K003/code/main.go", "package main\n")
	byHand(t, here.root, "sample/stories/S004.md", titled("four by hand"))
	byHand(t, here.root, "sample/stories/S09-x.md", "almost a number")

	out := here.mustExchange(t)

	want := []gitstore.Renumbered{
		{Project: "acme/repo/sample", Type: "spike", From: 3, To: 10, Created: gitstore.Commit{SHA: created}},
		{Project: "acme/repo/sample", Type: "story", From: 4, To: 11, Created: gitstore.Commit{SHA: there.git(t, "rev-parse", "--short", "HEAD")}},
	}
	changed := here.git(t, "rev-parse", "--short", "HEAD^1")
	for n := range want {
		want[n].Changed.SHA = changed
		if len(out.Renumbered) != 2 || out.Renumbered[n] != want[n] {
			t.Fatalf("renumbered = %+v, want %+v", out.Renumbered, want)
		}
	}
	if said := here.git(t, "show", "--no-patch", "--format=%B", changed); !strings.Contains(said, "sample: spike 3 is now 10, because another host created 3\nsample: story 4 is now 11") {
		t.Errorf("the commit says %q, want the new numbers", said)
	}
	there.mustExchange(t)
	for _, h := range []host{here, there} {
		checkContent(t, h.root, "sample/stories/S003.md", titled("three from there"))
		checkContent(t, h.root, "sample/spikes/K004/README.md", spikeText)
		checkContent(t, h.root, "sample/spikes/K010/README.md", spikeText)
		checkContent(t, h.root, "sample/spikes/K010/code/main.go", "package main\n")
		checkContent(t, h.root, "sample/stories/S011.md", titled("four by hand"))
		if h.has("sample/spikes/K003") || h.has("sample/stories/S004.md") {
			t.Error("a record has both numbers")
		}
	}
}

func TestOfTwoIterationsWithOneNumberTheOneNotSentYetTakesAnotherAndItsItemsFollowIt(t *testing.T) {
	here, there, _ := twoHosts(t)
	const iteration = "---\nstatus: open\n---\n# X\n"
	for _, h := range []host{there, here} {
		name := map[host]string{there: "there", here: "here"}[h]
		mustWrite(t, h.Store, "create", "sample/iterations/02.md", strings.Replace(iteration, "X", name, 1))
		mustWrite(t, h.Store, "create", "sample/stories/S003.md", inSecond(titled("from "+name)))
	}
	mustWrite(t, here.Store, "move", story, inSecond(before))
	mustWrite(t, there.Store, "change", "sample/stories/S002.md", inSecond(titled("b")))
	there.mustExchange(t)

	out := here.mustExchange(t)

	if len(out.Renumbered) != 2 || out.Renumbered[0].Type != "iteration" || out.Renumbered[0].To != 3 || out.Renumbered[1].To != 4 {
		t.Errorf("renumbered = %+v, want the iteration 3 and the story 4", out.Renumbered)
	}
	checkContent(t, here.root, "sample/iterations/02.md", strings.Replace(iteration, "X", "there", 1))
	checkContent(t, here.root, "sample/stories/S003.md", inSecond(titled("from there")))
	checkContent(t, here.root, "sample/iterations/03.md", strings.Replace(iteration, "X", "here", 1))
	inThird := func(content string) string { return strings.Replace(content, "iteration: 1\n", "iteration: 3\n", 1) }
	checkContent(t, here.root, "sample/stories/S004.md", inThird(titled("from here")))
	checkContent(t, here.root, story, inThird(before))
	checkContent(t, here.root, "sample/stories/S002.md", inSecond(titled("b")))
	there.mustExchange(t)
	checkSame(t, here, there)
}

// What is the same in both is in no difference between them, and is still of one and of the other.
func TestOfTwoSpikesWithOneNumberAndTheSameCodeEachKeepsItsOwn(t *testing.T) {
	here, there, _ := twoHosts(t)
	for _, h := range []host{there, here} {
		mustWrite(t, h.Store, "create 3", "sample/spikes/K003/README.md", strings.Replace(spikeText, "# a", "# "+h.root, 1))
		byHand(t, h.root, "sample/spikes/K003/main.go", "package main\n")
		byHand(t, h.root, "sample/spikes/K003/run.go", map[bool]string{true: "package here\n", false: "package main\n"}[h == here])
	}
	there.mustSync(t)
	byHand(t, here.root, "sample/spikes/K003/ignored.log", "mine")

	here.mustSync(t)

	there.mustSync(t)
	checkSame(t, here, there)
	for place, code := range map[string]string{"K003": "package main\n", "K004": "package here\n"} {
		checkContent(t, there.root, "sample/spikes/"+place+"/main.go", "package main\n")
		checkContent(t, there.root, "sample/spikes/"+place+"/run.go", code)
	}
	checkContent(t, here.root, "sample/spikes/K004/ignored.log", "mine")
}

func TestTwoHostsWithNoCommonHistoryKeepAllTheirRecords(t *testing.T) {
	first, _, remote := twoHosts(t)
	second := newHost(t, remote)
	mustWrite(t, second.Store, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, second.Store, "create iteration", "sample/iterations/01.md", "---\nstatus: open\n---\n# other\n")
	mustWrite(t, second.Store, "create story", story, titled("other"))

	second.mustExchange(t)
	first.mustExchange(t)

	checkSame(t, first, second)
	checkContent(t, first.root, story, before)
	checkContent(t, first.root, "sample/stories/S003.md", inSecond(titled("other")))
}

func TestTheLinkToACommitOfThisHostIsGivenOnlyWhenItWasSent(t *testing.T) {
	here, there, remote := twoHosts(t)
	const address = "https://me:word@git.example.com/acme/records.git"
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+remote+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", address)
	here = host{gitstore.New(here.root, "acme/repo", address), here.root}
	for _, sent := range []bool{false, true} {
		mustWrite(t, there.Store, "create", map[bool]string{false: "sample/stories/S003.md", true: "sample/stories/S005.md"}[sent], titled("there"))
		there.mustExchange(t)
		mustWrite(t, here.Store, "create", map[bool]string{false: "sample/stories/S003.md", true: "sample/stories/S005.md"}[sent], titled("here"))
		var out gitstore.Outcome
		if sent {
			out = here.mustExchange(t)
		} else {
			t.Run("not sent", func(t *testing.T) {
				gittest.BeforeGit(t, "push", standin.Fail("fatal: cut\n", 128))
				out = here.Exchange()
			})
		}
		if len(out.Renumbered) != 1 {
			t.Fatalf("outcome = %+v, want one new number", out)
		}
		record := out.Renumbered[0]
		if want := "https://git.example.com/acme/records/commit/" + there.git(t, "rev-parse", "HEAD"); record.Created.URL != want {
			t.Errorf("the commit of the other host is at %q, want %q", record.Created.URL, want)
		}
		want := ""
		if sent {
			want = "https://git.example.com/acme/records/commit/" + here.git(t, "rev-parse", "HEAD^1")
		}
		if record.Changed.URL != want {
			t.Errorf("sent %v: the commit of this host is at %q, want %q", sent, record.Changed.URL, want)
		}
		here.mustExchange(t)
		there.mustExchange(t)
	}
}

func TestABugWithTheNumberOfAnItemThatWasSentIsStillABugWithTheNextOne(t *testing.T) {
	const bug = "---\nstatus: pending\n---\n# It stops\n\n## Evidence\n\nIt stops.\n"
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "create 3", "sample/stories/S003.md", titled("three from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create 3", "sample/bugs/B003.md", bug)

	out := here.mustExchange(t)

	if len(out.Renumbered) != 1 || out.Renumbered[0].Type != "bug" || out.Renumbered[0].To != 4 {
		t.Errorf("renumbered = %+v, want the bug 3 as 4", out.Renumbered)
	}
	checkContent(t, here.root, "sample/bugs/B004.md", bug)
}
