package gitstore_test

import (
	"strings"
	"testing"
)

func unplanned(content string) string { return strings.Replace(content, "iteration: 1\n", "", 1) }

func TestAnItemPutInTheBacklogByHandIsCommittedAsAnyOther(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, "sample/stories/S002.md", "---\nstatus: pending\n---\n# a\n")
	byHand(t, root, "sample/stories/S003.md", "---\nstatus: urgent\n---\n# a\n")

	mustWrite(t, store, "another", "sample/stories/S004.md", before)

	checkCommits(t, root, "another A sample/stories/S004.md", "sample backlog: S002 changed by hand A sample/stories/S002.md")
	checkStatus(t, root, "?? acme/repo/sample/stories/S003.md\n")
}

func TestAnItemThatOneHostTakesToTheBacklogOrOutOfItHasWhatTheOtherWroteInIt(t *testing.T) {
	here, there := withTwoIterations(t)
	const report = "sample/spikes/K003/README.md"
	mustWrite(t, here.Store, "move", report, unplanned(spikeText))
	here.mustSync(t)
	mustWrite(t, there.Store, "change", report, spikeText+"more\n")
	there.mustSync(t)
	here.mustSync(t)

	checkSame(t, here, there)
	checkContent(t, there.root, report, unplanned(spikeText)+"more\n")

	mustWrite(t, there.Store, "move", report, inSecond(spikeText)+"more\n")
	there.mustSync(t)
	mustWrite(t, here.Store, "change", report, strings.Replace(unplanned(spikeText), "# a", "# b", 1)+"more\n")
	here.mustSync(t)
	there.mustSync(t)

	checkSame(t, here, there)
	checkContent(t, there.root, report, strings.Replace(inSecond(spikeText), "# a", "# b", 1)+"more\n")
}

func TestOfTwoItemsWithOneNumberTheOneOfTheBacklogOrTheOtherTakesTheNext(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, there.Store, "create", "sample/bugs/B003.md", titled("from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create", "sample/stories/S003.md", titled("from here"))
	here.mustExchange(t)
	there.mustExchange(t)
	checkContent(t, there.root, "sample/stories/S004.md", titled("from here"))

	mustWrite(t, there.Store, "create", "sample/stories/S005.md", titled("five from there"))
	there.mustExchange(t)
	mustWrite(t, here.Store, "create", "sample/stories/S005.md", titled("five from here"))
	here.mustExchange(t)
	there.mustExchange(t)

	checkSame(t, here, there)
	checkContent(t, there.root, "sample/bugs/B003.md", titled("from there"))
	checkContent(t, there.root, "sample/stories/S005.md", titled("five from there"))
	checkContent(t, there.root, "sample/stories/S006.md", titled("five from here"))
}
