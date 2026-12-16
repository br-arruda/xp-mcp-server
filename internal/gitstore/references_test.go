package gitstore_test

import (
	"strings"
	"testing"
)

func dependingOn(title, numbers string) string {
	return strings.Replace(titled(title), "status:", "depends_on: "+numbers+"\nstatus:", 1)
}

func TestWhatAnItemOfThisHostDependsOnFollowsTheNewNumberAndThatOfTheOtherStays(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "create 3", "sample/it01/S003.md", titled("three from there"))
	mustWrite(t, there.Store, "create 4", "sample/it01/S004.md", dependingOn("four from there", "[3]"))
	mustWrite(t, there.Store, "change 2", "sample/it01/S002.md", dependingOn("b", "[3] # theirs"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create iteration", "sample/it02/iteration.md", "---\ntitle: b\nstatus: open\n---\n")
	mustWrite(t, here.Store, "create 3", "sample/it02/K003/README.md", strings.Replace(spikeText, "---\n", "---\ndepends_on: [1]\n", 1))
	mustWrite(t, here.Store, "create 4", "sample/it01/S004.md", dependingOn("four from here", "[3, 2]"))
	mustWrite(t, here.Store, "create 5", "sample/it01/S005.md", dependingOn("five from here", "\n  - 4 # first\n  - 3"))
	mustWrite(t, here.Store, "change 1", story, dependingOn("a", "[3]"))
	byHand(t, here.root, "sample/it01/S006.md", dependingOn("by hand", "[4]"))

	out := here.mustExchange(t)

	if len(out.Renumbered) != 2 || out.Renumbered[0].To != 7 || out.Renumbered[1].To != 8 {
		t.Fatalf("renumbered = %+v, want 3 as 7 and 4 as 8", out.Renumbered)
	}
	if changed := here.git(t, "show", "--no-renames", "--format=", "--name-only", "HEAD^1"); !strings.Contains(changed, "S001.md") ||
		!strings.Contains(changed, "S005.md") || !strings.Contains(changed, "S006.md") || !strings.Contains(changed, "K007/README.md") {
		t.Errorf("the commit of the new numbers has %q, want also what depends on them", changed)
	}
	there.mustExchange(t)
	checkSame(t, here, there)
	for file, want := range map[string]string{
		"S001.md": dependingOn("a", "[7]"), "S002.md": dependingOn("b", "[3] # theirs"),
		"S003.md": titled("three from there"), "S004.md": dependingOn("four from there", "[3]"),
		"S005.md": dependingOn("five from here", "\n  - 8 # first\n  - 7"), "S006.md": dependingOn("by hand", "[8]"),
		"S008.md": dependingOn("four from here", "[7, 2]"),
	} {
		checkContent(t, here.root, "sample/it01/"+file, want)
	}
	checkContent(t, here.root, "sample/it02/K007/README.md", strings.Replace(spikeText, "---\n", "---\ndepends_on: [1]\n", 1))
	if left := here.git(t, "status", "--porcelain"); left != "" {
		t.Errorf("git status = %q, want all committed", left)
	}
}
