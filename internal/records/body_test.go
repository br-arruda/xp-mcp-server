package records_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheBodyOfARecordIsAllThatIsBelowItsFields(t *testing.T) {
	project := read(t, sampleTree())
	for content, want := range map[string]string{
		storyFile: storyFile[strings.LastIndex(storyFile, "---\n")+4:],
		string(withWindowsLineEnds(storyTop)) + "One\r\n\r\nTwo": "One\r\n\r\nTwo",
		iterationFile:                           "",
		strings.TrimSuffix(iterationFile, "\n"): "",
	} {
		if got, err := project.Body(storyPath, []byte(content)); err != nil || got != want {
			t.Errorf("Body() = %q, %v, want %q", got, err, want)
		}
	}
	if got, err := project.Body(storyPath, []byte("---\ntitle: a\n")); err == nil || !strings.Contains(err.Error(), storyPath+":1: ") || got != "" {
		t.Errorf("Body() of a file whose fields do not end = %q, %v, want its problem", got, err)
	}
}

func TestReplacingTheBodyChangesNoByteOfTheFields(t *testing.T) {
	const body = "\n## Acceptance criteria\r\n\n- One\n\n## Notes\nlast"
	fields := storyByHand[:strings.Index(storyByHand, "Some text.")]

	if got := change(t, storyPath, storyByHand, records.SetBody(body)); got != fields+body {
		t.Errorf("changed file =\n%q\nwant\n%q", got, fields+body)
	}
	if got := change(t, "sample/it06/iteration.md", strings.TrimSuffix(iterationFile, "\n"), records.SetBody("Review.")); got != iterationFile+"Review." {
		t.Errorf("changed file =\n%q\nwant\n%q", got, iterationFile+"Review.")
	}
}

func TestABodyWithoutASectionThatIsNeededIsRefused(t *testing.T) {
	for body, says := range map[string]string{
		"## Notes\n\na\n":                         `"## Acceptance criteria" is missing`,
		"## Acceptance criteria\n\n## Notes\n":    `"## Acceptance criteria" is empty`,
		"## Acceptance criteria\n\na\n\n```\nb\n": "never closes",
		"## Acceptance criteria\n\n\xff\n":        "not UTF-8",
	} {
		changed, err := read(t, sampleTree()).Change(storyPath, []byte(storyFile), records.SetBody(body))

		if err == nil || !strings.Contains(err.Error(), says) || changed != nil {
			t.Errorf("Change() to %q = %s, %v, want an error with %q", body, changed, err, says)
		}
	}
}

func TestABodyWithSectionsIsNotReplacedWhileTheirNamesAreNotKnown(t *testing.T) {
	tree := sampleTree()
	tree[projectPath].Data = []byte("---\nsections: [a]\n---\n")

	changed, err := read(t, tree).Change(storyPath, []byte(storyFile), records.SetBody("## Notes\n"))

	if err == nil || !strings.Contains(err.Error(), projectPath+":2: ") || changed != nil {
		t.Errorf("Change() = %s, %v, want it refused with the problem of project.md", changed, err)
	}
}

func TestAFileThatIsNotUTF8IsAProblemOnItsLine(t *testing.T) {
	tree := sampleTree()
	tree[storyPath].Data = []byte(storyTop + "## Acceptance criteria\n\ncaf\xe9\n")

	checkProblems(t, read(t, tree), []expected{{storyPath, 8, "not UTF-8"}})
}

func TestAnItemIsReadAsItWouldBeWithAnotherContent(t *testing.T) {
	project := readWithoutProblems(t, sampleTree())
	item := project.Iterations[0].Items[0]

	changed := project.ItemWith(item, []byte(strings.Replace(storyFile, "- It continues from the last part.", "- Other.", 1)))

	item.AcceptanceCriteria = strings.Replace(item.AcceptanceCriteria, "- It continues from the last part.", "- Other.", 1)
	if !reflect.DeepEqual(changed, item) {
		t.Errorf("ItemWith() = %+v, want %+v", changed, item)
	}
}
