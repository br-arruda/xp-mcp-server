package records_test

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const storyFile = `---
title: Retry an upload that was cut
status: in_progress
position: 2
points: 3
created_at: 2026-12-01T10:00:00.000Z
updated_at: 2026-12-02T10:00:00.000Z
started_at: 2026-12-02T10:00:00.000Z
started_by: ana
theme: uploads
origin: K074
---

## Acceptance criteria

- It continues from the last part.

` + "```md\n## Findings\n```" + `

## Notes

Nothing yet.
`

const spikeFile = `---
title: Does the store confirm each part?
status: done
position: 1
time_box: 2h
closed_at: 2026-12-02
---

## Uncertainties

Is a confirmation lost when the line falls?

## Findings

It is not.
`

const iterationFile = `---
title: Uploads
status: open
created_at: 2026-12-01
---
`

const projectFile = `---
---
`

func sampleTree() fstest.MapFS {
	return treeOf(map[string]string{
		"sample/project.md":          projectFile,
		"sample/it06/iteration.md":   iterationFile,
		"sample/it06/S066.md":        storyFile,
		"sample/it06/K074/README.md": spikeFile,
	})
}

func treeOf(files map[string]string) fstest.MapFS {
	tree := fstest.MapFS{}
	for path, content := range files {
		tree[path] = &fstest.MapFile{Data: []byte(content)}
	}
	return tree
}

func read(t *testing.T, tree fstest.MapFS) records.Project {
	t.Helper()
	project, err := records.Read(tree, "sample")
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	return project
}

func readWithoutProblems(t *testing.T, tree fstest.MapFS) records.Project {
	t.Helper()
	project := read(t, tree)
	if len(project.Problems) != 0 {
		t.Fatalf("problems = %v, want none", project.Problems)
	}
	return project
}

func TestAProjectIsReadWithItsIterationsAndItsItemsByPosition(t *testing.T) {
	project := readWithoutProblems(t, sampleTree())

	want := []records.Iteration{{
		Path: "sample/it06/iteration.md", Number: 6, Title: "Uploads", Status: "open", CreatedAt: "2026-12-01",
		Items: []records.Item{
			{
				Path: "sample/it06/K074/README.md", Type: "spike", Number: 74, Iteration: 6,
				Title: "Does the store confirm each part?", Status: "done", Position: 1, TimeBox: "2h", ClosedAt: "2026-12-02",
				Uncertainties: "Is a confirmation lost when the line falls?", Findings: "It is not.",
			},
			{
				Path: "sample/it06/S066.md", Type: "story", Number: 66, Iteration: 6,
				Title: "Retry an upload that was cut", Status: "in_progress", Position: 2, Points: 3,
				CreatedAt: "2026-12-01T10:00:00.000Z", UpdatedAt: "2026-12-02T10:00:00.000Z",
				StartedAt: "2026-12-02T10:00:00.000Z", StartedBy: "ana", Theme: "uploads", Origin: "K074",
				AcceptanceCriteria: "- It continues from the last part.\n\n```md\n## Findings\n```",
			},
		},
	}}
	if project.Label != "sample" || project.Path != "sample/project.md" || !reflect.DeepEqual(project.Iterations, want) {
		t.Errorf("Read() = %+v, want the iterations %+v", project, want)
	}
}

func TestIterationsAreReadByNumberAndNumbersGrowPastTheirZeros(t *testing.T) {
	project := readWithoutProblems(t, treeOf(map[string]string{
		"sample/project.md":          projectFile,
		"sample/it100/iteration.md":  iterationFile,
		"sample/it100/S1000.md":      storyFile,
		"sample/it20/iteration.md":   iterationFile,
		"another/it30/iteration.md":  iterationFile,
		"another/project.md":         projectFile,
		"sample/it20/K009/README.md": spikeFile,
	}))

	if len(project.Iterations) != 2 || project.Iterations[0].Number != 20 || project.Iterations[1].Number != 100 {
		t.Fatalf("iterations = %+v, want 20 and 100", project.Iterations)
	}
	if number := project.Iterations[1].Items[0].Number; number != 1000 {
		t.Errorf("number = %d, want 1000", number)
	}
}

func TestItemsAtTheSamePositionAreReadByNumber(t *testing.T) {
	tree := sampleTree()
	tree["sample/it06/S010.md"] = tree["sample/it06/S066.md"]

	items := readWithoutProblems(t, tree).Iterations[0].Items

	if items[1].Number != 10 || items[2].Number != 66 {
		t.Errorf("items = %+v, want 10 before 66", items)
	}
}

func TestAFileWithWindowsLineEndsIsReadAsTheSameText(t *testing.T) {
	tree := sampleTree()
	tree["sample/it06/S066.md"].Data = withWindowsLineEnds(storyFile)

	got := readWithoutProblems(t, tree)

	if want := readWithoutProblems(t, sampleTree()); !reflect.DeepEqual(got, want) {
		t.Errorf("Read() = %+v, want %+v", got, want)
	}
}

func TestFilesThatAreNotRecordsAreIgnored(t *testing.T) {
	tree := sampleTree()
	for _, path := range []string{
		"sample/notes.md", "sample/diagram.png", "sample/drafts/S001.md", "sample/it06/notes.md", "sample/it06/S066.png",
		"sample/it06/S066/screen.png", "sample/it06/k8s.md", "sample/it06/s3.md", "sample/it06/K074/main.go",
		"sample/it06/K074/S001.md", "sample/it06/K074/sample/README.md", "sample/it06/README.md", "sample/items/x.md",
	} {
		tree[path] = &fstest.MapFile{Data: []byte("not a record")}
	}

	project := readWithoutProblems(t, tree)

	if len(project.Iterations) != 1 || len(project.Iterations[0].Items) != 2 {
		t.Errorf("iterations = %+v, want only the records", project.Iterations)
	}
}

func TestItemsWithoutAPositionAreReadAfterTheOthersByNumber(t *testing.T) {
	without := strings.Replace(storyFile, "position: 2\n", "", 1)
	tree := sampleTree()
	tree["sample/it06/S010.md"] = &fstest.MapFile{Data: []byte(without)}
	tree["sample/it06/S002.md"] = &fstest.MapFile{Data: []byte(without)}

	var numbers []int
	for _, item := range readWithoutProblems(t, tree).Iterations[0].Items {
		numbers = append(numbers, item.Number)
	}

	if want := []int{74, 66, 2, 10}; !reflect.DeepEqual(numbers, want) {
		t.Errorf("items = %v, want %v", numbers, want)
	}
}

func TestAProjectThatDoesNotExistIsAnError(t *testing.T) {
	if _, err := records.Read(sampleTree(), "other"); err == nil {
		t.Error("Read() error = nil, want one")
	}
}

func TestSettingsAreReadWithEnglishForTheSectionsThatAreNotNamed(t *testing.T) {
	tree := sampleTree()
	tree["sample/project.md"].Data = []byte(`---
language:
  mode: fixed
  language: Portuguese
storage:
  decisions: {storage: repository, path: docs/decisions/}
sections:
  acceptance_criteria: Critérios de aceite
---
`)
	tree["sample/it06/S066.md"].Data = []byte(`---
title: Título
status: pending
position: 2
---
## Critérios de aceite
Um
`)

	project := readWithoutProblems(t, tree)

	want := records.Settings{
		Language: records.Language{Mode: "fixed", Language: "Portuguese"},
		Storage:  map[string]records.Destination{"decisions": {Storage: "repository", Path: "docs/decisions/"}},
		Sections: map[string]string{
			"acceptance_criteria": "Critérios de aceite", "uncertainties": "Uncertainties", "findings": "Findings",
		},
	}
	if !reflect.DeepEqual(project.Settings, want) {
		t.Errorf("settings = %+v, want %+v", project.Settings, want)
	}
	if got := project.Iterations[0].Items[1].AcceptanceCriteria; got != "Um" {
		t.Errorf("acceptance criteria = %q, want %q", got, "Um")
	}
}
