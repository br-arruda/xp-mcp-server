package records_test

import (
	"reflect"
	"strings"
	"testing"
)

func TestAnItemSaysItsTagsOnceEachWhateverTheirCapitalsAndTheSpacesAroundThem(t *testing.T) {
	for written, want := range map[string][]string{
		"tags: [cli, docs]\n":                   {"cli", "docs"},
		"tags:\n  - CLI # first\n  - ' docs'\n": {"cli", "docs"},
		"tags: [Docs, docs, DOCS]\n":            {"docs"},
		"tags: [ux-review, v1.2, a_b, ação]\n":  {"ux-review", "v1.2", "a_b", "ação"},
		"tags: [2026, null, true]\n":            {"2026", "null", "true"},
		"tags: []\n":                            nil,
		"tags:\n":                               nil,
	} {
		tree := sampleTree()
		tree[storyPath].Data = []byte(storyWith(written))

		story := itemOf(t, readWithoutProblems(t, tree), 66)

		if !reflect.DeepEqual(story.Tags, want) {
			t.Errorf("with %q the tags = %q, want %q", written, story.Tags, want)
		}
	}
}

func TestTagsThatAreNotAListOfWordsAreAProblemAndTheWordsThatCanBeReadStay(t *testing.T) {
	for written, want := range map[string]struct {
		says string
		tags []string
	}{
		"tags: docs\n":              {`the field "tags" needs a list of words, such as [cli, docs]`, nil},
		"tags: [docs, two words]\n": {`"two words" in the field "tags" is not a word; write`, []string{"docs"}},
		"tags: [docs, '']\n":        {`"" in the field "tags" is not a word`, []string{"docs"}},
		"tags: [-x, docs]\n":        {`"-x" in the field "tags" is not a word`, []string{"docs"}},
		"tags: [[docs]]\n":          {`"tags" holds a list or a group of fields inside the list; write`, nil},
		"tags:\n  name: docs\n":     {`the field "tags" needs a list of words`, nil},
	} {
		tree := sampleTree()
		tree[storyPath].Data = []byte(storyWith(written))

		project := read(t, tree)

		if len(project.Problems) != 1 || !strings.Contains(project.Problems[0].Text, want.says) || project.Problems[0].Line < 4 {
			t.Errorf("with %q the problems = %v, want one with %q and its line", written, project.Problems, want.says)
		}
		if story := itemOf(t, project, 66); !reflect.DeepEqual(story.Tags, want.tags) {
			t.Errorf("with %q the tags = %q, want %q", written, story.Tags, want.tags)
		}
	}
}
