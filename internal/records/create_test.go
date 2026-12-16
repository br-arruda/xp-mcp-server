package records_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const createdAt = "2026-12-16T10:00:00.000Z"

func checkFile(t *testing.T, file records.File, err error, path, content string) {
	t.Helper()
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if file.Path != path || string(file.Content) != content {
		t.Errorf("file = %s\n%s\nwant %s\n%s", file.Path, file.Content, path, content)
	}
}

func TestAnIterationIsCreatedOpenWithTheNextNumber(t *testing.T) {
	file, err := read(t, sampleTree()).NewIteration(records.NewIteration{Title: "Downloads", CreatedAt: createdAt})

	checkFile(t, file, err, "sample/it07/iteration.md", `---
title: Downloads
status: open
created_at: 2026-12-16T10:00:00.000Z
updated_at: 2026-12-16T10:00:00.000Z
---
`)
}

func TestAStoryIsCreatedPendingAtTheEndOfItsIterationWithTheNextNumber(t *testing.T) {
	file, err := read(t, sampleTree()).NewStory(records.NewStory{
		Iteration: 6, Title: "Stop: at 3", Points: 2, Theme: "uploads", Origin: "K074", CreatedAt: createdAt,
		AcceptanceCriteria: "- One\n- Two\n",
	})

	checkFile(t, file, err, "sample/it06/S075.md", `---
title: 'Stop: at 3'
status: pending
position: 3
points: 2
created_at: 2026-12-16T10:00:00.000Z
updated_at: 2026-12-16T10:00:00.000Z
origin: K074
theme: uploads
---

## Acceptance criteria

- One
- Two
`)
}

func TestASpikeIsCreatedInItsOwnFolder(t *testing.T) {
	file, err := read(t, sampleTree()).NewSpike(records.NewSpike{
		Iteration: 6, Title: "Is it fast?", TimeBox: "2h", CreatedAt: createdAt, Uncertainties: "One",
	})

	checkFile(t, file, err, "sample/it06/K075/README.md", `---
title: Is it fast?
status: pending
position: 3
time_box: 2h
created_at: 2026-12-16T10:00:00.000Z
updated_at: 2026-12-16T10:00:00.000Z
---

## Uncertainties

One
`)
}

func TestTheFirstRecordsOfAProjectHaveTheNumberOne(t *testing.T) {
	tree := treeOf(map[string]string{"sample/project.md": projectFile})
	iteration, err := read(t, tree).NewIteration(records.NewIteration{Title: "First", CreatedAt: createdAt})
	checkPath(t, iteration, err, "sample/it01/iteration.md")
	tree[iteration.Path] = &fstest.MapFile{Data: iteration.Content}

	story, err := read(t, tree).NewStory(records.NewStory{Iteration: 1, Title: "a", CreatedAt: createdAt, AcceptanceCriteria: "b"})

	checkPath(t, story, err, "sample/it01/S001.md")
}

func checkPath(t *testing.T, file records.File, err error, path string) {
	t.Helper()
	if err != nil || file.Path != path {
		t.Fatalf("path = %q (%v), want %q", file.Path, err, path)
	}
}

func TestANewItemGoesAfterTheLargestPositionAndAfterTheItemsWithoutOne(t *testing.T) {
	asked := records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a"}
	tree := sampleTree()
	tree[storyPath].Data = []byte(strings.Replace(storyFile, "position: 2", "position: 40", 1))
	if file, err := read(t, tree).NewStory(asked); err != nil || !strings.Contains(string(file.Content), "position: 41\n") {
		t.Errorf("file = %s (%v), want the position 41", file.Content, err)
	}

	tree[storyPath].Data = []byte(strings.Replace(storyFile, "position: 2\n", "", 1))
	file, err := read(t, tree).NewStory(asked)
	if err != nil {
		t.Fatalf("NewStory() error = %v", err)
	}
	tree[file.Path] = &fstest.MapFile{Data: file.Content}
	if items := readWithoutProblems(t, tree).Iterations[0].Items; items[2].Path != file.Path {
		t.Errorf("items = %+v, want the new one last", items)
	}
}

func TestTheNextNumberCountsBrokenRecordsAndNamesThatAreAlmostRight(t *testing.T) {
	for path, want := range map[string]string{
		"sample/it06/S080.md": "sample/it06/S081.md",
		"sample/it06/S90.md":  "sample/it06/S091.md",
	} {
		tree := sampleTree()
		tree[path] = &fstest.MapFile{Data: []byte("broken")}

		file, err := read(t, tree).NewStory(records.NewStory{Iteration: 6, Title: "a", CreatedAt: createdAt, AcceptanceCriteria: "b"})

		checkPath(t, file, err, want)
	}
}

func TestANewRecordThatWouldBeBrokenIsRefused(t *testing.T) {
	project := read(t, sampleTree())
	cases := []struct {
		name  string
		story records.NewStory
		says  string
	}{
		{"no title", records.NewStory{Iteration: 6, AcceptanceCriteria: "a"}, `"title" is`},
		{"points out of the scale", records.NewStory{Iteration: 6, Title: "a", Points: 4, AcceptanceCriteria: "a"}, "13 or 21"},
		{"no criteria", records.NewStory{Iteration: 6, Title: "a"}, `"## Acceptance criteria" is empty`},
		{"a heading in the criteria", records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a\n\n## Notes\n\nb"}, "heading of level 2"},
		{"an iteration that does not exist", records.NewStory{Iteration: 9, Title: "a", AcceptanceCriteria: "a"}, "iteration 9 does not exist"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file, err := project.NewStory(c.story)

			if err == nil || !strings.Contains(err.Error(), c.says) || file.Content != nil {
				t.Errorf("NewStory() = %s, %v, want an error with %q", file.Content, err, c.says)
			}
		})
	}
}

func TestATitleOfAnyCharactersSurvives(t *testing.T) {
	for _, title := range hostileTitles {
		t.Run(title, func(t *testing.T) {
			tree := sampleTree()
			file, err := read(t, tree).NewStory(records.NewStory{Iteration: 6, Title: title, CreatedAt: createdAt, AcceptanceCriteria: "a"})
			if err != nil {
				t.Fatalf("NewStory() error = %v", err)
			}
			tree[file.Path] = &fstest.MapFile{Data: file.Content}

			if got := readWithoutProblems(t, tree).Iterations[0].Items[2].Title; got != title {
				t.Errorf("title = %q, want %q, from\n%s", got, title, file.Content)
			}
		})
	}
}

func TestATitleIsQuotedOnlyWhenYAMLNeedsIt(t *testing.T) {
	for title, want := range map[string]string{
		"Retry \U0001F680 an upload, (again)": "title: Retry \U0001F680 an upload, (again)\n",
		"\U0001F680: it's #1 # now":           "title: '\U0001F680: it''s #1 # now'\n",
		"no":                                  "title: 'no'\n",
	} {
		file, err := read(t, sampleTree()).NewStory(records.NewStory{Iteration: 6, Title: title, CreatedAt: createdAt, AcceptanceCriteria: "a"})

		if err != nil || !strings.Contains(string(file.Content), want) {
			t.Errorf("file = %s (%v), want %s", file.Content, err, want)
		}
	}
}
