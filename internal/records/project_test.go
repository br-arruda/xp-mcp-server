package records_test

import (
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestAProjectIsCreatedWithTheRepositoryItBelongsTo(t *testing.T) {
	file, err := records.NewProject("sample", "example.com/acme/sample")
	checkFile(t, file, err, projectPath, "---\nrepository: example.com/acme/sample\n---\n")

	project := readWithoutProblems(t, fstest.MapFS{file.Path: {Data: file.Content}})

	if project.Settings.Repository != "example.com/acme/sample" {
		t.Errorf("repository = %q, want the one it was created with", project.Settings.Repository)
	}
}

func TestTheFileOfAProjectIsReadAloneWithItsProblems(t *testing.T) {
	tree := sampleTree()
	tree[projectPath].Data = []byte("---\nlanguage:\n  mode: user\nname: a\n---\n")
	tree[storyPath].Data = []byte("broken")

	project := records.ReadProject(tree, "sample")

	if project.Settings.Language.Mode != "user" || len(project.Iterations) != 0 {
		t.Errorf("project = %+v, want its settings alone", project)
	}
	checkProblems(t, project, []expected{{projectPath, 4, `no field "name"`}})
}

func TestAFileOfTheLayoutSaysTheRecordItBelongsTo(t *testing.T) {
	for path, want := range map[string]string{
		"sample/project.md": "sample/project.md", "sample/it06/iteration.md": "sample/it06/iteration.md",
		"sample/it06/S066.md": "S066.md", "sample/it07/S066.md": "S066.md",
		"sample/it06/K074/README.md": "K074", "sample/it06/K074/main.go": "K074", "sample/it06/K074/lib/S066.md": "K074",
		"sample": "", "project.md": "", "sample/xp.db": "", "sample/it6/iteration.md": "", "sample/it06/S66.md": "",
		"sample/it06/K074": "", "sample/it06/S066.md/README.md": "", "sample/iterations/6/66.md": "", "sample/it06/notes.md": "",
		"other/sample/it06/S066.md": "", "sample/it06/K074.md": "", "sample/it06/K074/code/": "",
	} {
		if got := records.RecordOf(path); got != want {
			t.Errorf("RecordOf(%q) = %q, want %q", path, got, want)
		}
	}
}
