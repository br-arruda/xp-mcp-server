package core_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const storyText = "\n## Acceptance criteria\n\n- [x] It works.\n"

func TestTheTextOfARecordIsAllThatIsBelowItsFields(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")

	story := readText(t, workspace, core.ItemName{Number: "S001"})
	iteration := readText(t, workspace, core.ItemName{Number: "1", Type: "iteration"})

	want := core.Text{Project: "sample", Type: "story", Number: 1, Path: pathOf("sample/stories/S001.md"), Text: storyText, Version: story.Version}
	if story != want || len(story.Version) != 16 {
		t.Errorf("ReadText() = %+v, want %+v", story, want)
	}
	if iteration.Type != "iteration" || iteration.Text != "" || iteration.Path != pathOf("sample/iterations/01.md") || iteration.Version == "" {
		t.Errorf("ReadText() of the iteration = %+v, want it empty with its path and version", iteration)
	}
	for says, name := range map[string]core.ItemName{
		"1 is a story, not a spike": {Number: "1", Type: "spike"}, "story, spike or bug 7 does not exist": {Number: "7"},
		"iteration 7 does not exist": {Number: "7", Type: "iteration"},
	} {
		checkRefused(t, "ReadText()", errorOf(workspace.ReadText(name)), says)
	}
}

func TestATextIsReplacedOrAddedToByteForByteWithoutChangingTheFields(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	item := readItem(t, workspace, "1")
	fields := strings.TrimSuffix(files(t)["acme/repo/sample/stories/S001.md"], storyText)
	replaced := "Why.\r\n" + storyText + "\n## Notes\n\tç \U0001F680"

	text, err := workspace.ChangeText(core.TextChange{Number: "1", Version: readText(t, workspace, core.ItemName{Number: "1"}).Version, Text: replaced})
	if err != nil || text.Text != replaced || files(t)["acme/repo/sample/stories/S001.md"] != fields+replaced {
		t.Errorf("ChangeText() = %+v, %v, want %q below the same fields", text, err, replaced)
	}
	added, err := workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "\n\n## More\n"})
	if err != nil || added.Text != replaced+"\n\n## More\n" || added != readText(t, workspace, core.ItemName{Number: "1"}) {
		t.Errorf("ChangeText() with append = %+v, %v, want %q", added, err, replaced+"\n\n## More\n")
	}
	if now := readItem(t, workspace, "1"); !reflect.DeepEqual(fieldsOf(now), fieldsOf(item)) {
		t.Errorf("item = %+v, want it and its version as before, %+v", now, item)
	}
	if log := lastCommits(t, "1"); log != "sample it01: S001 text changed\n" {
		t.Errorf("log = %q", log)
	}
}

func TestATextChangedSinceItWasReadIsNotReplacedAndTheRefusalCarriesIt(t *testing.T) {
	workspace := newProject(t)
	read := readText(t, workspace, core.ItemName{Number: "1", Type: "iteration"})
	replaceByHand(t, "sample/iterations/01.md", "# First\n", "# First\nBy hand.\n")

	_, err := workspace.ChangeText(core.TextChange{Number: "1", Type: "iteration", Version: read.Version, Text: "Mine."})

	current := readText(t, workspace, core.ItemName{Number: "1", Type: "iteration"})
	answer, _ := json.Marshal(current)
	want := "the text of iteration 1 changed since version " + read.Version + " was read, and nothing was written; merge your text into " +
		"the text as it is now, below, and try again with its version:\n" + string(answer)
	var stale core.StaleText
	if current.Text != "By hand.\n" || err == nil || err.Error() != want || !errors.As(err, &stale) || stale.Current != current {
		t.Errorf("ChangeText() error = %v, want %q", err, want)
	}
}

func TestATextChangeGivesEitherTheVersionReadOrAppendNeitherBothNorNone(t *testing.T) {
	workspace := newProject(t)
	for _, change := range []core.TextChange{{Number: "1", Type: "iteration"}, {Number: "1", Type: "iteration", Append: true, Version: "a"}} {
		checkRefused(t, "ChangeText()", errorOf(workspace.ChangeText(change)), "to replace it, or append, to add to its end")
	}
}

func TestATextKeepsTheSectionsTheRecordNeeds(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	before := files(t)
	version := readText(t, workspace, core.ItemName{Number: "1"}).Version
	for text, says := range map[string]string{
		"Only prose.\n": `"## Acceptance criteria" is missing`, "## Acceptance criteria\n": `"## Acceptance criteria" is empty`,
		storyText + "\xff": "not UTF-8",
	} {
		checkRefused(t, "ChangeText()", errorOf(workspace.ChangeText(core.TextChange{Number: "1", Version: version, Text: text})), says)
	}
	checkSameFiles(t, before)
	changed := strings.Replace(storyText, "It works.", "It works twice.", 1)
	if _, err := workspace.ChangeText(core.TextChange{Number: "1", Version: version, Text: changed}); err != nil {
		t.Fatal(err)
	}
	if criteria := readItem(t, workspace, "1").AcceptanceCriteria; criteria != "- [x] It works twice." {
		t.Errorf("criteria = %q, want the ones of the text", criteria)
	}
}

func TestTheTextOfWhatIsClosedIsStillWrittenButNotTheSectionsOfAnItem(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	done := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done"})
	closeIteration(t, workspace, core.IterationClosing{Number: "1"})

	_, appended := workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "- and more\n"})
	_, notes := workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "\n## Notes\n\nSlower than expected.\n"})
	_, review := workspace.ChangeText(core.TextChange{Number: "1", Type: "iteration", Append: true, Text: "The review.\n"})

	checkRefused(t, "ChangeText() in the criteria", appended, "never changes again", "under a heading of its own")
	if notes != nil || review != nil {
		t.Errorf("ChangeText() of notes and of a review errors = %v and %v, want both written", notes, review)
	}
	if now := readItem(t, workspace, "1"); !reflect.DeepEqual(fieldsOf(now), fieldsOf(done)) {
		t.Errorf("item = %+v, want it as it was done, %+v", now, done)
	}
}

func TestWhatIsAddedToTheEndWithNoVersionNeverChangesASectionOfAnOpenItem(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	story, spike, before := readItem(t, workspace, "1"), readItem(t, workspace, "2"), files(t)

	for _, change := range []core.TextChange{{Number: "1", Text: "- and more\n"}, {Number: "2", Text: "- and this?\n"}, {Number: "2", Text: "\n## Findings\n\nIt does.\n"}} {
		change.Append = true
		checkRefused(t, "ChangeText()", errorOf(workspace.ChangeText(change)), "nothing was written", "a heading of its own", "with its version")
	}
	checkSameFiles(t, before)
	for _, number := range []string{"1", "2"} {
		if _, err := workspace.ChangeText(core.TextChange{Number: number, Append: true, Text: "\n## Notes\n\nSlow.\n"}); err != nil {
			t.Errorf("ChangeText() of %s with a heading of its own error = %v", number, err)
		}
	}
	if now := []core.Item{fieldsOf(readItem(t, workspace, "1")), fieldsOf(readItem(t, workspace, "2"))}; !reflect.DeepEqual(now, []core.Item{fieldsOf(story), fieldsOf(spike)}) {
		t.Errorf("items = %+v, want them as before", now)
	}
}

func TestAFileThatIsNotUTF8IsNeitherAnsweredNorWrittenAndItsPathIsKnown(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	replaceByHand(t, "sample/stories/S001.md", "It works.", "caf\xe9")

	checkRefused(t, "ReadText()", errorOf(workspace.ReadText(core.ItemName{Number: "1"})), "S001.md:11: ", "not UTF-8")
	checkRefused(t, "ChangeText()", errorOf(workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "a"})), "not UTF-8")
	if path := readItem(t, workspace, "1").Path; path != pathOf("sample/stories/S001.md") {
		t.Errorf("the path of the item = %q", path)
	}
}

func TestATextWithACopyOfItsFileBesideItKeepsInACommitWhatAPersonAdded(t *testing.T) {
	workspace := newProject(t)
	createIteration(t, workspace, "First")
	createStory(t, workspace, "1", "a")
	content := files(t)["acme/repo/sample/stories/S001.md"]
	writeByHand(t, "sample/stories/S001 copy.md", content)
	writeByHand(t, "sample/stories/S001.md", content+"\nadded by hand\n")
	read := readText(t, workspace, core.ItemName{Number: "1"})

	_, err := workspace.ChangeText(core.TextChange{Number: "1", Version: read.Version, Text: strings.Replace(read.Text, "added by hand", "by xp", 1)})

	if err != nil {
		t.Fatalf("ChangeText() error = %v", err)
	}
	if log := lastCommits(t, "2"); !strings.Contains(log, "S001 changed by hand") {
		t.Errorf("commits = %q, want the change by hand apart", log)
	}
}

func TestWhatIsAddedToATextHasOneEmptyLineBeforeItUnlessAListOrATableGoesOn(t *testing.T) {
	for _, test := range []struct{ text, more, want string }{
		{"Why.\n", "## Extra\n", "Why.\n\n## Extra\n"},
		{"Why.\n\n", "\n## Extra\n", "Why.\n\n## Extra\n"},
		{"Why.", "- a\n", "Why.\n\n- a\n"},
		{"## Notes\n", "```sh\n", "## Notes\n\n```sh\n"},
		{"- a\n", "- b\n", "- a\n- b\n"},
		{"- a\n", "\n- b\n", "- a\n\n- b\n"},
		{"- a\n", "1. b\n", "- a\n\n1. b\n"},
		{"1. a\n", "2. b\n", "1. a\n2. b\n"},
		{"| a |\n", "| b |\n", "| a |\n| b |\n"},
		{"", "## Goal\n", "## Goal\n"},
	} {
		workspace := newProject(t)
		createIteration(t, workspace, "First")
		read := readText(t, workspace, core.ItemName{Number: "1", Type: "iteration"})
		_, err := workspace.ChangeText(core.TextChange{Number: "1", Type: "iteration", Text: test.text, Version: read.Version})
		if err != nil {
			t.Fatal(err)
		}

		added, err := workspace.ChangeText(core.TextChange{Number: "1", Type: "iteration", Text: test.more, Append: true})

		if err != nil || added.Text != test.want {
			t.Errorf("%q with %q added = %q (%v), want %q", test.text, test.more, added.Text, err, test.want)
		}
	}
}
