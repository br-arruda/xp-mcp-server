package records_test

import (
	"errors"
	"fmt"
	"github.com/br-arruda/xp-mcp-server/internal/records"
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

func TestANewItemHasItsTagsOnlyWhenGiven(t *testing.T) {
	project := read(t, sampleTree())
	story, storyErr := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a", Tags: []string{"cli", "docs"}})
	spike, spikeErr := project.NewSpike(records.NewSpike{Iteration: 6, Title: "a", TimeBox: "2h", Uncertainties: "a", Tags: []string{"cli"}})
	bug, bugErr := project.NewBug(records.NewBug{Iteration: 6, Title: "a", Evidence: "a", Tags: []string{"ux"}})
	plain, plainErr := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a"})

	for content, want := range map[string]string{string(story.Content): "\ntags: [cli, docs]\n", string(spike.Content): "\ntags: [cli]\n", string(bug.Content): "\ntags: [ux]\n"} {
		if !strings.Contains(content, want) {
			t.Errorf("item = %s, want %q", content, want)
		}
	}
	if err := errors.Join(storyErr, spikeErr, bugErr, plainErr); err != nil || strings.Contains(string(plain.Content), "tags") {
		t.Errorf("story = %s (%v), want no tags", plain.Content, err)
	}
}

func TestTagsAreWrittenOnOneLineWhateverFormTheyHad(t *testing.T) {
	for before, want := range map[string]string{
		"":                           "tags: [cli, docs]\n---\n",
		"tags: [ux] # why\n":         "\ntags: [cli, docs] # why\ncreated_at",
		"tags:\n- ux\n- Docs\n":      "\ntags: [cli, docs]\ncreated_at",
		"tags:\n  - ux\n# of more\n": "\ntags: [cli, docs]\n# of more\ncreated_at",
	} {
		project := read(t, sampleTree())

		content, err := project.Change(storyPath, []byte(storyWith(before)), records.SetField("tags", []string{"cli", "docs"}))

		if err != nil || !strings.Contains(string(content), want) {
			t.Errorf("from %q Change() = %s (%v), want %q", before, content, err, want)
		}
	}
}

func TestTagsAreGivenBackInLowerCaseEachOnceOrRefusedWhenOneIsNoWord(t *testing.T) {
	if tags, err := records.Tags([]string{" Docs", "CLI", "docs ", "ação"}); err != nil || !reflect.DeepEqual(tags, []string{"docs", "cli", "ação"}) {
		t.Errorf("Tags() = %q, %v, want each once, in lower case", tags, err)
	}
	for _, given := range []string{"two words", "", "-x", "a,b", "#x"} {
		if _, err := records.Tags([]string{"docs", given}); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q is not a tag", given)) {
			t.Errorf("Tags(%q) error = %v, want it refused", given, err)
		}
	}
}
