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
	mustWrite(t, there.Store, "create 3", "sample/stories/S003.md", titled("three from there"))
	mustWrite(t, there.Store, "create 4", "sample/stories/S004.md", dependingOn("four from there", "[3]"))
	mustWrite(t, there.Store, "change 2", "sample/stories/S002.md", dependingOn("b", "[3] # theirs"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create iteration", "sample/iterations/02.md", "---\nstatus: open\n---\n# b\n")
	mustWrite(t, here.Store, "create 3", "sample/spikes/K003/README.md", strings.Replace(spikeText, "---\n", "---\ndepends_on: [1]\n", 1))
	mustWrite(t, here.Store, "create 4", "sample/stories/S004.md", dependingOn("four from here", "[3, 2]"))
	mustWrite(t, here.Store, "create 5", "sample/stories/S005.md", dependingOn("five from here", "\n  - 4 # first\n  - 3"))
	mustWrite(t, here.Store, "change 1", story, dependingOn("a", "[3]"))
	byHand(t, here.root, "sample/stories/S006.md", dependingOn("by hand", "[4]"))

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
		checkContent(t, here.root, "sample/stories/"+file, want)
	}
	checkContent(t, here.root, "sample/spikes/K007/README.md", strings.Replace(spikeText, "---\n", "---\ndepends_on: [1]\n", 1))
	if left := here.git(t, "status", "--porcelain"); left != "" {
		t.Errorf("git status = %q, want all committed", left)
	}
}

func TestOnlyTheNewNumbersOfItemsOfTheSameProjectAreFollowedAndOnlyInWhatIsOfThisHost(t *testing.T) {
	here, there, _ := twoHosts(t)
	iteration := "---\nstatus: open\n---\n# %\n"
	for _, h := range []struct {
		host
		name string
	}{{here, "here"}, {there, "there"}} {
		mustWrite(t, h.Store, "create iteration", "sample/iterations/02.md", strings.Replace(iteration, "%", h.name, 1))
		mustWrite(t, h.Store, "create 3", "sample/stories/S003.md", titled("three from "+h.name))
		mustWrite(t, h.Store, "create 4", "sample/stories/S004.md", dependingOn("the same in both", "[3]"))
	}
	mustWrite(t, here.Store, "create 5", "sample/stories/S005.md", dependingOn("five", "[2, 3]"))
	for _, file := range [][2]string{
		{"project.md", "---\n---\n"}, {"iterations/01.md", strings.Replace(iteration, "%", "a", 1)},
		{"stories/S003.md", titled("three")}, {"stories/S004.md", dependingOn("four", "[3]")},
	} {
		mustWrite(t, here.Store, "create in another project", "other/"+file[0], file[1])
	}
	there.mustExchange(t)

	out := here.mustExchange(t)

	if len(out.Renumbered) != 2 || out.Renumbered[0].Type != "iteration" || out.Renumbered[0].To != 3 || out.Renumbered[1].To != 6 {
		t.Fatalf("renumbered = %+v, want iteration 2 as 3 and story 3 as 6", out.Renumbered)
	}
	there.mustExchange(t)
	checkSame(t, here, there)
	for file, want := range map[string]string{
		"sample/stories/S004.md": dependingOn("the same in both", "[3]"),
		"sample/stories/S005.md": dependingOn("five", "[2, 6]"),
		"other/stories/S004.md":  dependingOn("four", "[3]"),
	} {
		checkContent(t, here.root, file, want)
	}
}
