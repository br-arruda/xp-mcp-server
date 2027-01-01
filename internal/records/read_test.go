package records_test

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const storyFile = `---
status: in_progress
iteration: 6
priority: low
points: 3
created_at: 2026-12-01T10:00:00.000Z
updated_at: 2026-12-02T10:00:00.000Z
started_at: 2026-12-02T10:00:00.000Z
started_by: ana
origin: K074
---
# Retry an upload that was cut

## Acceptance criteria

- It continues from the last part.

` + "```md\n## Findings\n```" + `

## Notes

Nothing yet.
`

const spikeFile = `---
status: done
iteration: 6
priority: high
time_box: 2h
closed_at: 2026-12-02
---
# Does the store confirm each part?

## Uncertainties

Is a confirmation lost when the line falls?

## Findings

It is not.
`

const iterationFile = `---
status: open
created_at: 2026-12-01
---
# Uploads
`

const projectFile = `---
---
`

func sampleTree() fstest.MapFS {
	return treeOf(map[string]string{
		"sample/project.md":            projectFile,
		"sample/iterations/06.md":      iterationFile,
		"sample/stories/S066.md":       storyFile,
		"sample/spikes/K074/README.md": spikeFile,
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

func TestAProjectIsReadWithItsIterationsAndItsItemsByNumber(t *testing.T) {
	project := readWithoutProblems(t, sampleTree())

	want := []records.Iteration{{
		Path: "sample/iterations/06.md", Number: 6, Title: "Uploads", Status: "open", CreatedAt: "2026-12-01",
		Items: []records.Item{
			{
				Path: "sample/stories/S066.md", Type: "story", Number: 66, Iteration: 6,
				Title: "Retry an upload that was cut", Status: "in_progress", Priority: "low", Points: 3,
				CreatedAt: "2026-12-01T10:00:00.000Z", UpdatedAt: "2026-12-02T10:00:00.000Z",
				StartedAt: "2026-12-02T10:00:00.000Z", StartedBy: "ana", Origin: "K074",
				AcceptanceCriteria: "- It continues from the last part.\n\n```md\n## Findings\n```",
			},
			{
				Path: "sample/spikes/K074/README.md", Type: "spike", Number: 74, Iteration: 6,
				Title: "Does the store confirm each part?", Status: "done", Priority: "high", TimeBox: "2h", ClosedAt: "2026-12-02",
				Uncertainties: "Is a confirmation lost when the line falls?", Findings: "It is not.",
			},
		},
	}}
	if project.Label != "sample" || project.Path != "sample/project.md" || !reflect.DeepEqual(project.Iterations, want) {
		t.Errorf("Read() = %+v, want the iterations %+v", project, want)
	}
}

func TestIterationsAreReadByNumberAndNumbersGrowPastTheirZeros(t *testing.T) {
	project := readWithoutProblems(t, treeOf(map[string]string{
		"sample/project.md":            projectFile,
		"sample/iterations/100.md":     iterationFile,
		"sample/stories/S1000.md":      inIteration(100, storyFile),
		"sample/iterations/20.md":      iterationFile,
		"another/iterations/30.md":     iterationFile,
		"another/project.md":           projectFile,
		"sample/spikes/K009/README.md": inIteration(20, spikeFile),
	}))

	if len(project.Iterations) != 2 || project.Iterations[0].Number != 20 || project.Iterations[1].Number != 100 {
		t.Fatalf("iterations = %+v, want 20 and 100", project.Iterations)
	}
	if number := project.Iterations[1].Items[0].Number; number != 1000 {
		t.Errorf("number = %d, want 1000", number)
	}
}

func TestAFileWithWindowsLineEndsIsReadAsTheSameText(t *testing.T) {
	tree := sampleTree()
	tree["sample/stories/S066.md"].Data = withWindowsLineEnds(storyFile)

	got := readWithoutProblems(t, tree)

	if want := readWithoutProblems(t, sampleTree()); !reflect.DeepEqual(got.Iterations, want.Iterations) || !reflect.DeepEqual(got.Settings, want.Settings) {
		t.Errorf("Read() = %+v, want %+v", got, want)
	}
}

func TestFilesThatAreNotRecordsAreIgnored(t *testing.T) {
	tree := sampleTree()
	for _, path := range []string{
		"sample/notes.md", "sample/diagram.png", "sample/drafts/a.md", "sample/stories/notes.md", "sample/iterations/notes.md", "sample/stories/S066.png",
		"sample/stories/S066/screen.png", "sample/spikes/k8s.md", "sample/stories/s3.md", "sample/spikes/K074/main.go",
		"sample/spikes/K074/S001.md", "sample/spikes/K074/sample/README.md", "sample/iterations/README.md", "sample/items/x.md",
	} {
		tree[path] = &fstest.MapFile{Data: []byte("not a record")}
	}

	project := readWithoutProblems(t, tree)

	if len(project.Iterations) != 1 || len(project.Iterations[0].Items) != 2 {
		t.Errorf("iterations = %+v, want only the records", project.Iterations)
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
	tree["sample/stories/S066.md"].Data = []byte(`---
status: pending
iteration: 6
priority: low
---
# Título
## Critérios de aceite
Um
`)

	project := readWithoutProblems(t, tree)

	want := records.Settings{
		Language: records.Language{Mode: "fixed", Language: "Portuguese"},
		Storage:  map[string]records.Destination{"decisions": {Storage: "repository", Path: "docs/decisions/"}},
		Sections: map[string]string{
			"acceptance_criteria": "Critérios de aceite", "evidence": "Evidence", "uncertainties": "Uncertainties", "findings": "Findings", "root_cause": "Root cause", "decisions": "Decisions", "result": "Result",
		},
	}
	if !reflect.DeepEqual(project.Settings, want) {
		t.Errorf("settings = %+v, want %+v", project.Settings, want)
	}
	if got := project.Iterations[0].Items[0].AcceptanceCriteria; got != "Um" {
		t.Errorf("acceptance criteria = %q, want %q", got, "Um")
	}
}
