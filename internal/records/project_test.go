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

func TestOnlyTheFilesOfTheLayoutAreRecords(t *testing.T) {
	for path, want := range map[string]bool{
		"sample/project.md": true, "sample/it06/iteration.md": true, "sample/it06/S066.md": true, "sample/it06/K074/README.md": true,
		"sample": false, "project.md": false, "sample/xp.db": false, "sample/it6/iteration.md": false, "sample/it06/S66.md": false,
		"sample/it06/K074/main.go": false, "sample/it06/K074": false, "sample/it06/S066.md/README.md": false,
		"sample/iterations/6/66.md": false, "sample/it06/notes.md": false, "other/sample/it06/S066.md": false, "sample/it06/K074.md": false,
	} {
		if got := records.IsRecord(path); got != want {
			t.Errorf("IsRecord(%q) = %t, want %t", path, got, want)
		}
	}
}
